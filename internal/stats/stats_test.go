package stats

import (
	"math"
	"testing"
)

func TestCheckSRM(t *testing.T) {
	// Balanced 50/50 split should NOT trigger SRM.
	balanced := CheckSRM([]int64{502, 498}, []float64{50, 50})
	if balanced.Mismatch {
		t.Fatalf("expected no SRM for 502 vs 498, got p=%g", balanced.PValue)
	}
	// Severely skewed split MUST trigger SRM (p < 0.001).
	skewed := CheckSRM([]int64{620, 380}, []float64{50, 50})
	if !skewed.Mismatch || skewed.PValue >= 0.001 {
		t.Fatalf("expected SRM for 620 vs 380, got mismatch=%v p=%g", skewed.Mismatch, skewed.PValue)
	}
}

func TestCompareBinomial(t *testing.T) {
	// 10% vs 14% with 2000 users each -> clearly significant and ~99%+ chance to beat control.
	res := CompareBinomial("treatment", 2000, 200, 2000, 280, 0.05, false)
	if !res.Significant {
		t.Fatalf("expected significant lift, got p=%g", res.PValue)
	}
	if res.RelativeLiftPct < 39 || res.RelativeLiftPct > 41 {
		t.Fatalf("expected ~40%% lift, got %.2f%%", res.RelativeLiftPct)
	}
	if res.ChanceToBeatControl < 0.99 {
		t.Fatalf("expected Bayesian chance > 0.99, got %.4f", res.ChanceToBeatControl)
	}
	if !res.IsWinner {
		t.Fatalf("expected treatment to be flagged as winner")
	}

	// Identical rates -> ~0.5 chance, not significant.
	flat := CompareBinomial("treatment", 500, 50, 500, 50, 0.05, false)
	if flat.Significant {
		t.Fatalf("expected non-significant for identical rates, got p=%g", flat.PValue)
	}
	if math.Abs(flat.ChanceToBeatControl-0.5) > 0.02 {
		t.Fatalf("expected chance ~0.5, got %.4f", flat.ChanceToBeatControl)
	}

	// Decrease is good (e.g. error rate dropping from 5% to 2%).
	errDrop := CompareBinomial("treatment", 1000, 50, 1000, 20, 0.05, true)
	if !errDrop.IsWinner || errDrop.ChanceToBeatControl < 0.99 {
		t.Fatalf("expected error drop to be winner, got winner=%v chance=%.4f p=%g", errDrop.IsWinner, errDrop.ChanceToBeatControl, errDrop.PValue)
	}
}

func TestCompareContinuous(t *testing.T) {
	// Mean 10 vs 12 with variance ~16, n=500 each.
	n := int64(500)
	sumC := float64(n) * 10.0
	sumSqC := float64(n-1)*16.0 + (sumC*sumC)/float64(n)
	sumV := float64(n) * 12.0
	sumSqV := float64(n-1)*16.0 + (sumV*sumV)/float64(n)

	res := CompareContinuous("treatment", n, sumC, sumSqC, n, sumV, sumSqV, 0.05, false)
	if !res.Significant || res.PValue > 0.001 {
		t.Fatalf("expected highly significant Welch t-test, got p=%g", res.PValue)
	}
	if res.ChanceToBeatControl < 0.99 {
		t.Fatalf("expected Bayesian chance > 0.99, got %.4f", res.ChanceToBeatControl)
	}
}

func TestSampleSizeBinomial(t *testing.T) {
	// 10% baseline, 20% relative MDE (to 12%), alpha=0.05, power=0.8 -> ~3842 per variant.
	n := SampleSizeBinomial(0.10, 0.20, 0.05, 0.80)
	if n < 3500 || n > 4200 {
		t.Fatalf("expected ~3842 per variant, got %d", n)
	}
}

func TestInverseNormalCDF(t *testing.T) {
	z95 := InverseNormalCDF(0.975)
	if math.Abs(z95-1.95996) > 0.001 {
		t.Fatalf("expected ~1.96, got %f", z95)
	}
}

func TestCompareRatio(t *testing.T) {
	// Control: 500 users, mean num=1.0, mean den=10.0 -> ratio=0.10
	// Treatment: 500 users, mean num=1.5, mean den=10.0 -> ratio=0.15 (+50% lift)
	n := int64(500)
	// Let num_i and den_i vary cleanly around means with low variance
	sumNumC, sumNumSqC := float64(n)*1.0, float64(n-1)*0.25+float64(n)*1.0
	sumDenC, sumDenSqC := float64(n)*10.0, float64(n-1)*1.0+float64(n)*100.0
	crossC := float64(n) * 10.0

	sumNumV, sumNumSqV := float64(n)*1.5, float64(n-1)*0.25+float64(n)*2.25
	sumDenV, sumDenSqV := float64(n)*10.0, float64(n-1)*1.0+float64(n)*100.0
	crossV := float64(n) * 15.0

	res := CompareRatio("treatment", n, sumNumC, sumNumSqC, sumDenC, sumDenSqC, crossC, n, sumNumV, sumNumSqV, sumDenV, sumDenSqV, crossV, 0.05, false)
	if math.Abs(res.RateOrMean-0.15) > 0.001 || math.Abs(res.ControlRateOrMean-0.10) > 0.001 {
		t.Fatalf("unexpected ratios: ctrl=%f var=%f", res.ControlRateOrMean, res.RateOrMean)
	}
	if !res.Significant || !res.IsWinner || res.RelativeLiftPct < 49 || res.RelativeLiftPct > 51 {
		t.Fatalf("expected significant ~50%% winner, got %+v", res)
	}

	// Zero denominator must be safe (no panic, no NaN).
	zero := CompareRatio("treatment", 10, 0, 0, 0, 0, 0, 10, 0, 0, 0, 0, 0, 0.05, false)
	if math.IsNaN(zero.PValue) || math.IsNaN(zero.RateOrMean) || zero.Significant {
		t.Fatalf("expected safe zero-denominator result, got %+v", zero)
	}
}
