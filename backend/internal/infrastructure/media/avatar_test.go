package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"testing"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, h/2, color.RGBA{R: 200, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNormalize_CropsResizesAndReencodes(t *testing.T) {
	out, err := Normalize(pngBytes(t, 1200, 800))
	if err != nil {
		t.Fatal(err)
	}
	img, format, err := image.Decode(bytes.NewReader(out))
	if err != nil || format != "jpeg" {
		t.Fatalf("saída deveria ser JPEG: %v %s", err, format)
	}
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 512 {
		t.Errorf("tamanho %v, esperado 512x512", b)
	}
	small, _ := Normalize(pngBytes(t, 100, 300))
	cfg, _ := jpeg.DecodeConfig(bytes.NewReader(small))
	if cfg.Width != 100 || cfg.Height != 100 {
		t.Errorf("imagem pequena não deve ser ampliada: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestNormalize_RejectsNonImagesAndPolyglots(t *testing.T) {
	for name, data := range map[string][]byte{
		"html":  []byte("<html><script>alert(1)</script></html>"),
		"vazio": {},
		"svg":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
	} {
		if _, err := Normalize(data); !errors.Is(err, ErrInvalidImage) {
			t.Errorf("%s: esperado ErrInvalidImage, veio %v", name, err)
		}
	}
}

func TestAvatarStore_SaveOwnsDeleteAndTooLarge(t *testing.T) {
	s, err := NewAvatarStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	url, err := s.SaveAvatar(context.Background(), bytes.NewReader(pngBytes(t, 64, 64)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, PublicPrefix) || !s.Owns(url) {
		t.Fatalf("url inesperada: %s", url)
	}
	path, err := s.Path(strings.TrimPrefix(url, PublicPrefix))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("arquivo não gravado")
	}
	s.Delete(url)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("arquivo deveria ter sido apagado")
	}

	for _, bad := range []string{"../../etc/passwd", "x.jpg", "https://evil.com/a.jpg", PublicPrefix + "../a.jpg"} {
		if s.Owns(bad) {
			t.Errorf("não deveria aceitar %q", bad)
		}
	}
	if _, err := s.Path("../segredo"); err == nil {
		t.Error("path traversal deveria ser recusado")
	}
	if _, err := s.SaveAvatar(context.Background(), bytes.NewReader(make([]byte, MaxUploadBytes+10))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("arquivo grande: %v", err)
	}
}
