package web

import (
	"errors"
	"net/http"
	"strings"

	"ncc/internal/proto"
	"ncc/internal/store"
)

func (s *server) ingest(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		writeError(w, http.StatusUnauthorized, "código ausente")
		return
	}
	id, err := s.st.ServerIDByToken(token)
	if errors.Is(err, store.ErrBadToken) {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	var sample proto.Sample
	if !readJSON(w, r, proto.MaxBodyBytes, &sample) {
		return
	}
	if err := sample.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "amostra inválida: "+err.Error())
		return
	}
	switch err := s.st.AddSample(id, s.opts.Now(), sample); {
	case errors.Is(err, store.ErrNotFound): // removed meanwhile
		writeError(w, http.StatusUnauthorized, "código inválido")
	case err != nil:
		internalError(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
