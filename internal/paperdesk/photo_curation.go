package paperdesk

import (
	"errors"
	"strings"
)

const MaxPhotoAlbums = 12

type PhotoAlbum struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	PhotoIDs []string `json:"photoIds"`
}
type PhotoCuration struct {
	Favorites []string     `json:"favorites,omitempty"`
	Albums    []PhotoAlbum `json:"albums,omitempty"`
}

func validatePhotoIDList(ids []string) error {
	if len(ids) > MaxPhotos {
		return errors.New("collection contains more than 32 photos")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !validPhotoID(id) || seen[id] {
			return errors.New("invalid or duplicate collection photo ID")
		}
		seen[id] = true
	}
	return nil
}
func validatePhotoCuration(c *PhotoCuration) error {
	if c == nil {
		return nil
	}
	if e := validatePhotoIDList(c.Favorites); e != nil {
		return e
	}
	if len(c.Albums) > MaxPhotoAlbums {
		return errors.New("workspace supports up to 12 photo albums")
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, a := range c.Albums {
		name := strings.ToLower(strings.TrimSpace(a.Name))
		if !themeIDPattern.MatchString(a.ID) || ids[a.ID] || name == "" || !customTextOK(a.Name, 32) || names[name] {
			return errors.New("invalid or duplicate album ID or name")
		}
		ids[a.ID] = true
		names[name] = true
		if e := validatePhotoIDList(a.PhotoIDs); e != nil {
			return e
		}
	}
	return nil
}
func cloneCuration(c *PhotoCuration) *PhotoCuration {
	if c == nil {
		return nil
	}
	v := *c
	v.Favorites = append([]string(nil), c.Favorites...)
	v.Albums = append([]PhotoAlbum(nil), c.Albums...)
	for i := range v.Albums {
		v.Albums[i].PhotoIDs = append([]string(nil), v.Albums[i].PhotoIDs...)
	}
	return &v
}
