package api

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"

	"petgps/internal/security"
)

// GalleryLimit é o máximo de fotos extras por animal (além da principal). Vale para todos os tutores.
const GalleryLimit = 6

// readUploadedImage lê o campo "photo" (até 5 MB) e confere o tipo pelo conteúdo, não pelo nome.
func readUploadedImage(c *fiber.Ctx) (data []byte, contentType, ext string, err error) {
	fh, err := c.FormFile("photo")
	if err != nil {
		return nil, "", "", apiErr(400, "missing_file", "envie a foto no campo 'photo'")
	}
	if fh.Size > 5*1024*1024 {
		return nil, "", "", apiErr(413, "too_large", "a foto deve ter no máximo 5 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return nil, "", "", err
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, 5*1024*1024+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) > 5*1024*1024 {
		return nil, "", "", apiErr(413, "too_large", "a foto deve ter no máximo 5 MB")
	}
	contentType = http.DetectContentType(data)
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		return nil, "", "", apiErr(415, "invalid_image", "formato aceito: JPG, PNG ou WEBP")
	}
	return data, contentType, ext, nil
}

func newPhotoKey(petID, ext string) string {
	tok, _ := security.NewToken()
	return "pets/" + petID + "/" + strings.ToLower(tok[:16]) + "." + ext
}

// petGallery devolve as fotos extras do animal, da mais antiga para a mais nova.
func (s *Server) petGallery(ctx context.Context, petID string) ([]map[string]any, error) {
	items, err := s.queryList(ctx, `SELECT id, photo_key, created_at FROM pet_photos WHERE pet_id=$1 ORDER BY created_at, id`, petID)
	if err != nil {
		return nil, err
	}
	s.attachPhotos(items, "photo_key", "url")
	return items, nil
}

func (s *Server) addPetPhoto(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, mustPrincipal(c).UserID); err != nil {
		return err
	}
	data, ct, ext, err := readUploadedImage(c)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// trava o animal para duas fotos simultâneas não passarem do limite
	if _, err := tx.Exec(ctx, `SELECT 1 FROM pets WHERE id=$1 FOR UPDATE`, id); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM pet_photos WHERE pet_id=$1`, id).Scan(&count); err != nil {
		return err
	}
	if count >= GalleryLimit {
		return apiErr(422, "gallery_limit", "a galeria aceita até 6 fotos")
	}
	key := newPhotoKey(id, ext)
	if err := s.Store.Put(ctx, key, data, ct); err != nil {
		return err
	}
	var photoID string
	if err := tx.QueryRow(ctx, `INSERT INTO pet_photos(pet_id, photo_key) VALUES ($1,$2) RETURNING id`, id, key).Scan(&photoID); err != nil {
		_ = s.Store.Delete(ctx, key)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		_ = s.Store.Delete(ctx, key)
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": photoID, "url": s.Store.URL(key)})
}

func (s *Server) deletePetPhoto(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	photoID, err := paramUUID(c, "photoId")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	if err := s.ownedPet(ctx, id, mustPrincipal(c).UserID); err != nil {
		return err
	}
	var key string
	if err := s.DB.QueryRow(ctx, `DELETE FROM pet_photos WHERE id=$1 AND pet_id=$2 RETURNING photo_key`, photoID, id).Scan(&key); err != nil {
		return notFoundIf(err)
	}
	if err := s.Store.Delete(ctx, key); err != nil {
		s.Log.Warn("falha ao remover foto da galeria", "key", key, "err", err)
	}
	return c.SendStatus(204)
}

// setMainPetPhoto troca a foto principal por uma da galeria (a principal antiga vai para a galeria).
func (s *Server) setMainPetPhoto(c *fiber.Ctx) error {
	id, err := paramUUID(c, "id")
	if err != nil {
		return err
	}
	photoID, err := paramUUID(c, "photoId")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var main *string
	if err := tx.QueryRow(ctx, `SELECT photo_key FROM pets WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL FOR UPDATE`, id, mustPrincipal(c).UserID).Scan(&main); err != nil {
		return notFoundIf(err)
	}
	var key string
	if err := tx.QueryRow(ctx, `SELECT photo_key FROM pet_photos WHERE id=$1 AND pet_id=$2`, photoID, id).Scan(&key); err != nil {
		return notFoundIf(err)
	}
	if main != nil && *main != "" {
		if _, err := tx.Exec(ctx, `UPDATE pet_photos SET photo_key=$2 WHERE id=$1`, photoID, *main); err != nil {
			return err
		}
	} else if _, err := tx.Exec(ctx, `DELETE FROM pet_photos WHERE id=$1`, photoID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE pets SET photo_key=$2, updated_at=now() WHERE id=$1`, id, key); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"photo_url": s.Store.URL(key)})
}
