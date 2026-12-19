package fingerprint

import (
	"cmp"
	"slices"
)

type Reply struct {
	Text    string
	numbers []int
	minimum int
}

func (r Reply) Count() int { return len(r.numbers) }

func (r Reply) Valid() bool { return r.Count() > 0 && r.Count() >= r.minimum }

type Diagnostic struct {
	Index   int  `json:"index"`
	Parsed  int  `json:"parsed_numbers"`
	Minimum int  `json:"minimum_numbers"`
	Valid   bool `json:"accepted"`
}

type Sequence struct {
	Autocorrelation float64 `json:"autocorrelation"`
	SmallStepShare  float64 `json:"small_step_share"`
	ModelLike       bool    `json:"model_like"`
}

type Candidate struct {
	Model       string   `json:"model"`
	DisplayName string   `json:"display_name"`
	Family      string   `json:"family"`
	FamilyName  string   `json:"family_name"`
	Probability *float64 `json:"probability"`
	Score       float64  `json:"score"`
}

type Attribution struct {
	Decision         string       `json:"decision,omitempty"`
	Prediction       string       `json:"prediction"`
	PredictionName   string       `json:"prediction_name,omitempty"`
	Probability      *float64     `json:"probability"`
	Used             int          `json:"used_outputs"`
	FamilyPrediction string       `json:"family_prediction_name"`
	Sequence         *Sequence    `json:"sequence,omitempty"`
	Results          []Candidate  `json:"results"`
	Diagnostics      []Diagnostic `json:"diagnostics"`
}

func Prepare(text string, expected int) Reply {
	numbers := ParseNumbers(text)
	if expected > 0 && len(numbers) > expected {
		numbers = requestedNumbers(numbers, expected)
		text = joinNumbers(numbers)
	}
	return Reply{Text: text, numbers: numbers, minimum: minimumNumbers(expected)}
}

// Analyze returns nil when none of the replies contains enough valid numbers.
func Analyze(replies []Reply) *Attribution {
	d := active.Load()
	if d == nil || d.detector == nil || d.bank == nil {
		return nil
	}
	det, models := d.detector, d.bank.Models
	diagnostics := make([]Diagnostic, len(replies))
	var accepted [][]int
	for i, reply := range replies {
		valid := reply.Valid()
		diagnostics[i] = Diagnostic{Index: i, Parsed: reply.Count(), Minimum: reply.minimum, Valid: valid}
		if valid {
			accepted = append(accepted, reply.numbers)
		}
	}
	r := &Attribution{Used: len(accepted), Diagnostics: diagnostics}
	if r.Used == 0 {
		return nil
	}
	r.Sequence = sequenceShape(accepted, det.rerank != nil)
	if !r.Sequence.ModelLike {
		r.Decision = "not_model"
		return r
	}
	ranking, err := det.rankNumbers(accepted)
	if err != nil {
		return nil
	}
	var probabilities []float64
	if r.Used == ChallengeCount {
		probabilities = det.calibrate(ranking)
	} else {
		r.Decision = "partial"
	}
	r.Results = make([]Candidate, len(det.modelIDs))
	for i, id := range det.modelIDs {
		model := models[i]
		candidate := Candidate{
			Model: id, DisplayName: model.DisplayName, Family: model.Family, FamilyName: model.FamilyName,
			Score: ranking[i],
		}
		if probabilities != nil {
			probability := probabilities[i]
			candidate.Probability = &probability
		}
		r.Results[i] = candidate
	}
	slices.SortStableFunc(r.Results, func(a, b Candidate) int { return cmp.Compare(b.Score, a.Score) })
	top := r.Results[0]
	r.Prediction, r.PredictionName, r.Probability, r.FamilyPrediction = top.Model, top.DisplayName, top.Probability, top.FamilyName
	return r
}
