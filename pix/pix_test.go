package pix

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"math/rand"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// test that input matches the value we want. If not, report an error on t.
func testValue(t *testing.T, options Options, copyPaste string) {
	t.Helper()

	v, err := Pix(options)

	if err != nil {
		t.Errorf("Pix(%v) returned an error: %v", options, err)
	}

	if diff := cmp.Diff(copyPaste, v); diff != "" {
		t.Errorf("Pix(%v) mismatch:\n%s", options, diff)
	}

	vp, err := ReadPix(copyPaste)
	if err != nil {
		t.Errorf("ReadPix(%v) returned an error: %v", options, err)
	}

	if diff := cmp.Diff(options, vp); diff != "" {
		opJSON, _ := json.Marshal(options)
		t.Errorf("ReadPix('%s') mismatch:\n%s", opJSON, diff)
	}
}

func testError(t *testing.T, input Options, want error) {
	t.Helper()

	v, err := Pix(input)

	if err == nil {
		t.Errorf("Expected error for input %v but received %v", input, v)
	}

	if err.Error() != want.Error() {
		t.Errorf("Unexpected error for input %v: %v (expected %v)", input, err, want)
	}
}

func TestValues_FullOptions(t *testing.T) {
	tests := []struct {
		input Options
		want  string
	}{
		{Options{
			Name:        "Jonnas Fonini",
			Key:         "jonnasfonini@gmail.com",
			City:        "Marau",
			Amount:      20.67,
			Description: "Invoice #4",
		}, "00020126580014BR.GOV.BCB.PIX0122jonnasfonini@gmail.com0210Invoice #4520400005303986540520.675802BR5913Jonnas Fonini6005Marau62410503***50300017BR.GOV.BCB.BRCODE01051.0.06304CF13"},
		{Options{
			Name:        "Jonnas Fonini",
			Key:         "+5554000000000",
			City:        "Porto Alegre",
			Amount:      5.50,
			Description: "Lunch money",
		}, "00020126510014BR.GOV.BCB.PIX0114+55540000000000211Lunch money52040000530398654045.505802BR5913Jonnas Fonini6012Porto Alegre62410503***50300017BR.GOV.BCB.BRCODE01051.0.063044766"},
	}

	for _, tt := range tests {
		testValue(t, tt.input, tt.want)
	}
}

func TestValues_TransactionID(t *testing.T) {
	tests := []struct {
		input Options
		want  string
	}{
		{Options{
			Name:          "Jonnas Fonini",
			Key:           "jonnasfonini@gmail.com",
			City:          "Marau",
			Amount:        20.67,
			Description:   "Invoice #4",
			TransactionID: "99999",
		}, "00020126580014BR.GOV.BCB.PIX0122jonnasfonini@gmail.com0210Invoice #4520400005303986540520.675802BR5913Jonnas Fonini6005Marau624305059999950300017BR.GOV.BCB.BRCODE01051.0.0630401F3"},
	}

	for _, tt := range tests {
		testValue(t, tt.input, tt.want)
	}
}

func TestValues_WithoutAmount(t *testing.T) {
	tests := []struct {
		input Options
		want  string
	}{
		{Options{
			Name: "Jonnas Fonini",
			Key:  "jonnasfonini@gmail.com",
			City: "Marau",
		}, "00020126480014BR.GOV.BCB.PIX0122jonnasfonini@gmail.com02005204000053039865802BR5913Jonnas Fonini6005Marau62410503***50300017BR.GOV.BCB.BRCODE01051.0.063047418"},
	}

	for _, tt := range tests {
		testValue(t, tt.input, tt.want)
	}
}

func TestValues_ZeroAmount(t *testing.T) {
	options := Options{
		Name:   "Jonnas Fonini",
		Key:    "jonnasfonini@gmail.com",
		City:   "Marau",
		Amount: 0,
	}
	want := "00020126480014BR.GOV.BCB.PIX0122jonnasfonini@gmail.com02005204000053039865802BR5913Jonnas Fonini6005Marau62410503***50300017BR.GOV.BCB.BRCODE01051.0.063047418"

	testValue(t, options, want)
}

func TestValues_Errors(t *testing.T) {
	tests := []struct {
		input Options
		want  error
	}{
		{Options{}, errors.New("key must not be empty")},
		{Options{
			Key:  "jonnasfonini@gmail.com",
			Name: "Receiver long name to cause error",
			City: "Marau",
		}, errors.New("name must be at most 25 characters long")},
		{Options{
			Key:  "jonnasfonini@gmail.com",
			Name: "Jonnas",
			City: "Receiver city long name",
		}, errors.New("city must be at most 15 characters long")},
		{Options{
			Name: "Jonnas",
			Key:  "jonnasfonini@gmail.com",
		}, errors.New("city must not be empty")},
		{Options{
			City: "Marau",
			Key:  "jonnasfonini@gmail.com",
		}, errors.New("name must not be empty")},
		// Transaction ID invalid: too long (>25)
		{Options{
			Name:          "Jonnas",
			Key:           "jonnasfonini@gmail.com",
			City:          "Marau",
			TransactionID: "aaaaaaaaaaaaaaaaaaaaaaaaaa", // 26 a's
		}, errors.New("transaction id must be at most 25 characters long")},
		// Transaction ID invalid: non-alphanumeric character '-'
		{Options{
			Name:          "Jonnas",
			Key:           "jonnasfonini@gmail.com",
			City:          "Marau",
			TransactionID: "abc-def",
		}, errors.New("transaction id must be alphanumeric (letters and numbers only)")},
	}

	for _, tt := range tests {
		testError(t, tt.input, tt.want)
	}
}

// withCRC adds a valid CRC, so the input gets past that check and reaches the parser
func withCRC(t *testing.T, input string) string {
	t.Helper()

	input += "6304"
	crc, err := calculateCRC16(input)
	if err != nil {
		t.Fatal(err)
	}

	return input + crc
}

func TestReadPixRejectsMalformedInput(t *testing.T) {
	tests := []string{
		"00",
		"0002",
		"00aa",
		"0002012658",
		"000201",
	}

	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			if _, err := ReadPix(withCRC(t, input)); err == nil {
				t.Fatalf("ReadPix(%q) returned no error", input)
			}
		})
	}
}

func TestReadPixMalformedInputDoesNotPanic(t *testing.T) {
	random := rand.New(rand.NewSource(0))

	for i := 0; i < 1000; i++ {
		input := make([]byte, random.Intn(65))
		if _, err := random.Read(input); err != nil {
			t.Fatal(err)
		}

		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("ReadPix panicked for malformed input %q: %v", input, recovered)
				}
			}()

			_, _ = ReadPix(string(input))
			_, _ = ReadPix(withCRC(t, string(input)))
		}()
	}
}

func TestKeyAndDescriptionLength(t *testing.T) {
	options := Options{
		Name:        "Jonnas Fonini",
		Key:         "123e4567-e12b-12d1-a456-426655440000",
		City:        "Marau",
		Description: strings.Repeat("a", 37),
	}

	// 36 + 37 = 73 bytes fill field 26 up to its limit of 99
	copyPaste, err := Pix(options)
	if err != nil {
		t.Fatalf("Pix returned unexpected error at the limit: %v", err)
	}
	got, err := ReadPix(copyPaste)
	if err != nil {
		t.Fatalf("ReadPix returned unexpected error at the limit: %v", err)
	}
	if diff := cmp.Diff(options, got); diff != "" {
		t.Errorf("ReadPix mismatch at the limit:\n%s", diff)
	}

	want := errors.New("key and description must be at most 73 bytes long together")

	options.Description += "a"
	testError(t, options, want)

	// The limit is in bytes: "ã" takes two
	options.Description = strings.Repeat("ã", 19)
	testError(t, options, want)
}

func TestTransactionID_Valid25Alnum(t *testing.T) {
	// Exactly 25 alphanumeric characters
	validTxID := "ABCDEFGHIJKLMNOPQRSTUVWXY"
	options := Options{
		Name:          "Jonnas Fonini",
		Key:           "jonnasfonini@gmail.com",
		City:          "Marau",
		TransactionID: validTxID,
	}
	if _, err := Pix(options); err != nil {
		t.Errorf("Pix returned unexpected error for valid TransactionID: %v", err)
	}
}

// Generate a QR Code from a Pix Copy and Paste string and decode the result
func TestQrCodeContent(t *testing.T) {
	str := "00020126580014BR.GOV.BCB.PIX0122jonnasfonini@gmail.com0210Invoice #4520400005303986540520.675802BR5913Jonnas Fonini6005Marau62410503***50300017BR.GOV.BCB.BRCODE01051.0.06304CF13"

	options := QRCodeOptions{Content: str}

	qr, err := QRCode(options)

	if err != nil {
		t.Errorf("QRCode(%v) returned an error: %v", options, err)
	}

	img, _, err := image.Decode(bytes.NewReader(qr))

	if err != nil {
		t.Errorf("image.Decode returned an error: %v", err)
	}

	bmp, err := gozxing.NewBinaryBitmapFromImage(img)

	if err != nil {
		t.Errorf("gozxing.NewBinaryBitmapFromImage returned an error: %v", err)
	}

	qrReader := qrcode.NewQRCodeReader()
	result, err := qrReader.Decode(bmp, nil)

	if err != nil {
		t.Errorf("qrReader.Decode returned an error: %v", err)
	}

	if diff := cmp.Diff(result.String(), str); diff != "" {
		t.Errorf("QR Code content is unexpected:\n%s", diff)
	}
}

func TestReadPix_CRC(t *testing.T) {
	const valid = "00020126580014BR.GOV.BCB.PIX0122jonnasfonini@gmail.com0210Invoice #4520400005303986540520.675802BR5913Jonnas Fonini6005Marau62410503***50300017BR.GOV.BCB.BRCODE01051.0.06304CF13"

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"valid", valid, ""},
		{"lowercase CRC", strings.Replace(valid, "6304CF13", "6304cf13", 1), ""},
		{"changed amount", strings.Replace(valid, "20.67", "90.67", 1), "invalid Pix code: CRC does not match"},
		{"changed key", strings.Replace(valid, "jonnas", "jonnaz", 1), "invalid Pix code: CRC does not match"},
		{"without CRC", strings.TrimSuffix(valid, "6304CF13"), "invalid Pix code: missing CRC"},
		{"empty", "", "invalid Pix code: missing CRC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ReadPix(tt.input)

			got := ""
			if err != nil {
				got = err.Error()
			}

			if got != tt.want {
				t.Errorf("ReadPix(%q) returned %q (expected %q)", tt.input, got, tt.want)
			}
		})
	}
}
