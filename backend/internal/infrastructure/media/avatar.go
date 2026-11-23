// Package media trata as fotos de perfil enviadas pelos usuários.
package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // registra o decoder PNG
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registra o decoder WebP

	"github.com/will-ferr/Freela-Eventos/backend/internal/domain/shared"
)

const (
	MaxUploadBytes = 5 << 20 // limite do arquivo enviado
	maxPixels      = 40_000_000
	avatarSize     = 512
	// PublicPrefix é a rota que serve as fotos (ver handler.Files).
	PublicPrefix = "/api/v1/files/photos/"
)

var (
	ErrInvalidImage = shared.NewValidation("INVALID_IMAGE", "Envie uma foto JPG, PNG ou WebP.",
		shared.FieldError{Field: "photo", Message: "formato não suportado"})
	ErrTooLarge = shared.NewValidation("IMAGE_TOO_LARGE", "A foto deve ter até 5 MB.",
		shared.FieldError{Field: "photo", Message: "arquivo muito grande"})
	namePattern = regexp.MustCompile(`^[a-f0-9]{32}\.jpg$`)
)

// AvatarStore grava fotos em disco (volume do Docker). Cada envio é decodificado e
// re-codificado como JPEG 512×512: isso descarta EXIF (localização!), bloqueia
// arquivos poliglotas (HTML/JS disfarçado de imagem) e padroniza o tamanho.
type AvatarStore struct{ dir string }

func NewAvatarStore(dir string) (*AvatarStore, error) {
	photos := filepath.Join(dir, "photos")
	if err := os.MkdirAll(photos, 0o750); err != nil {
		return nil, fmt.Errorf("criando diretório de fotos: %w", err)
	}
	return &AvatarStore{dir: photos}, nil
}

func (s *AvatarStore) SaveAvatar(_ context.Context, r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return "", ErrInvalidImage
	}
	if len(data) > MaxUploadBytes {
		return "", ErrTooLarge
	}
	out, err := Normalize(data)
	if err != nil {
		return "", err
	}
	name := randomName() + ".jpg"
	tmp := filepath.Join(s.dir, "."+name+".tmp")
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, filepath.Join(s.dir, name)); err != nil { // gravação atômica
		_ = os.Remove(tmp)
		return "", err
	}
	return PublicPrefix + name, nil
}

// Normalize decodifica, recorta ao centro (quadrado), redimensiona e gera JPEG.
func Normalize(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInvalidImage
	}
	// Checa as dimensões antes de decodificar: evita "bombas" de descompressão.
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, ErrInvalidImage
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInvalidImage
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	origin := image.Pt(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2)
	crop := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(side, side))}
	size := min(side, avatarSize)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Owns diz se a URL aponta para uma foto deste armazenamento.
func (s *AvatarStore) Owns(url string) bool {
	name, ok := strings.CutPrefix(url, PublicPrefix)
	return ok && namePattern.MatchString(name)
}

func (s *AvatarStore) Delete(url string) {
	if name, ok := strings.CutPrefix(url, PublicPrefix); ok && namePattern.MatchString(name) {
		_ = os.Remove(filepath.Join(s.dir, name))
	}
}

// Path devolve o caminho no disco de um nome válido (o padrão impede path traversal).
func (s *AvatarStore) Path(name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", errors.New("nome inválido")
	}
	return filepath.Join(s.dir, name), nil
}

func randomName() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
