// BM25F: how well one stem scores in a record, weighing each field's
// frequency of it by the field and its length.

package search

import "math"

const (
	// saturation (BM25's k1) is how fast repeats of a word stop adding
	// score, and lengthNormalisation (its b) how much a long field dilutes
	// them.
	saturation          = 1.2
	lengthNormalisation = 0.75
)

var fieldWeights = map[string]float64{
	FieldTitle: 4, FieldBody: 2, FieldDescription: 2,
	FieldComment: 1, FieldRound: 1, FieldFailureReport: 1,
}

func (c *corpus) bm25(r *record, stem string) float64 {
	tf := 0.0
	for name, counts := range r.counts {
		if n := counts[stem]; n > 0 {
			tf += c.fieldPart(r, name, n)
		}
	}
	n, df := float64(len(c.records)), float64(len(c.postings[stem]))
	idf := math.Log(1 + (n-df+0.5)/(df+0.5))
	return idf * tf * (saturation + 1) / (tf + saturation)
}

// fieldParts splits stem's weighted frequency in r by field, with its sum.
func (c *corpus) fieldParts(r *record, stem string) (map[string]float64, float64) {
	parts, sum := map[string]float64{}, 0.0
	for name, counts := range r.counts {
		if n := counts[stem]; n > 0 {
			parts[name] = c.fieldPart(r, name, n)
			sum += parts[name]
		}
	}
	return parts, sum
}

func (c *corpus) fieldPart(r *record, name string, count int) float64 {
	average := float64(c.fieldWords[name]) / float64(c.fieldCounts[name])
	return weightOf(name) * float64(count) / (1 - lengthNormalisation + lengthNormalisation*float64(r.lengths[name])/average)
}

func weightOf(field string) float64 {
	if w, ok := fieldWeights[field]; ok {
		return w
	}
	return 1
}
