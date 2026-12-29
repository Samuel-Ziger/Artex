package server

import (
	"context"
	"encoding/json"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	gocvss31 "github.com/pandatix/go-cvss/31"
	gocvss40 "github.com/pandatix/go-cvss/40"
)

// calculateCVSS keeps numerical scoring deterministic. The specialist is still
// responsible for justifying each metric against the reproduced evidence.
func (s *Server) calculateCVSS(_ context.Context, raw json.RawMessage) (actool.Result, error) {
	var input struct {
		Vector string `json:"vector"`
	}
	if err := json.Unmarshal(raw, &input); err != nil || len(input.Vector) > 500 {
		return actool.Errorf("vetor inválido"), nil
	}
	vector := strings.TrimSpace(input.Vector)
	switch {
	case strings.HasPrefix(vector, "CVSS:4.0/"):
		cvss, err := gocvss40.ParseVector(vector)
		if err != nil {
			return actool.Errorf("vetor CVSS 4.0 inválido: " + err.Error()), nil
		}
		score := cvss.Score()
		rating, _ := gocvss40.Rating(score)
		return jsonResult(map[string]any{"version": "4.0", "vector": cvss.Vector(), "score": score, "rating": rating, "nomenclature": cvss.Nomenclature()})
	case strings.HasPrefix(vector, "CVSS:3.1/"):
		cvss, err := gocvss31.ParseVector(vector)
		if err != nil {
			return actool.Errorf("vetor CVSS 3.1 inválido: " + err.Error()), nil
		}
		score := cvss.BaseScore()
		rating, _ := gocvss31.Rating(score)
		return jsonResult(map[string]any{"version": "3.1", "vector": cvss.Vector(), "base_score": score, "base_rating": rating})
	}
	return actool.Errorf("use vetor CVSS:4.0/ ou CVSS:3.1/"), nil
}
