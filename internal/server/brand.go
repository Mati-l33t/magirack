package server

import (
	"net/http"
	"strings"

	"github.com/Mati-l33t/magirack/internal/store"
)

// saveBrand changes the name and logo at the top of the page.
func (s *Server) saveBrand(w http.ResponseWriter, r *http.Request) {
	var brand store.Brand
	if !s.readForm(w, r, &brand) {
		return
	}
	brand.Name = strings.TrimSpace(brand.Name)
	if !fitsSign(brand.Name) {
		s.reply(w, http.StatusBadRequest, failure{"the name can have up to 24 characters"})
		return
	}
	if brand.Logo != "" {
		if err := s.Icons.Keep(r.Context(), []string{brand.Logo}); err != nil {
			s.iconError(w, err)
			return
		}
	}
	if err := s.Store.SaveBrand(brand); err != nil {
		s.internalError(w, err)
		return
	}
	s.cleanIcons()
	w.WriteHeader(http.StatusNoContent)
}
