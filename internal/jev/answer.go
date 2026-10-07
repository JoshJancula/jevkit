package jev

import "fmt"

// AnswerJSON returns all parsed fields of an answer without a type tag.
func AnswerJSON(answer Answer) map[string]any {
	switch v := answer.(type) {
	case NoulAnswer:
		return map[string]any{"noul": v.Noul}
	case ScoreAnswer:
		out := map[string]any{"score": v.Score, "confidence": v.Confidence}
		if len(v.Legend) > 0 {
			out["legend"] = v.Legend
		}
		if len(v.Distribution) > 0 {
			out["distribution"] = v.Distribution
		}
		return out
	case ChoiceAnswer:
		return map[string]any{"choice": v.Choice, "confidence": v.Confidence, "probabilities": v.Probabilities}
	default:
		return map[string]any{"value": fmt.Sprint(answer)}
	}
}
