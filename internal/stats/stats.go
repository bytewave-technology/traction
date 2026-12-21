package stats

import (
	"math"
)

// SRMResult checks Sample Ratio Mismatch using Pearson's Chi-squared goodness-of-fit test.
type SRMResult struct {
	Observed []int64   `json:"observed"`
	Expected []float64 `json:"expected"`
	ChiSq    float64   `json:"chi_squared"`
	PValue   float64   `json:"p_value"`
	Mismatch bool      `json:"mismatch"` // true when p < 0.001
}

// VariantComparison holds both Frequentist and Bayesian metrics vs control.
type VariantComparison struct {
	VariantKey          string  `json:"variant_key"`
	Users               int64   `json:"users"`
	Conversions         int64   `json:"conversions"`
	RateOrMean          float64 `json:"rate_or_mean"`
	Variance            float64 `json:"variance"`
	ControlRateOrMean   float64 `json:"control_rate_or_mean"`
	RelativeLiftPct     float64 `json:"relative_lift_pct"`
	AbsoluteDiff        float64 `json:"absolute_diff"`
	CILow               float64 `json:"ci_low"`
	CIHigh              float64 `json:"ci_high"`
	Statistic           float64 `json:"statistic"` // Z-score or Welch's t
	PValue              float64 `json:"p_value"`
	Significant         bool    `json:"significant"`
	ChanceToBeatControl float64 `json:"chance_to_beat_control"` // 0..1 (Bayesian)
	ExpectedLoss        float64 `json:"expected_loss"`          // risk of shipping this variant
	IsWinner            bool    `json:"is_winner"`
	IsHarmful           bool    `json:"is_harmful"`
}

// CheckSRM compares observed user counts across variants against expected allocation weights.
func CheckSRM(observed []int64, weights []float64) SRMResult {
	res := SRMResult{
		Observed: observed,
		Expected: make([]float64, len(observed)),
		PValue:   1.0,
	}
	if len(observed) < 2 || len(observed) != len(weights) {
		return res
	}
	var totalObs int64
	var totalW float64
	for i := range observed {
		totalObs += observed[i]
		totalW += weights[i]
	}
	if totalObs < 20 || totalW <= 0 {
		return res
	}
	chiSq := 0.0
	for i := range observed {
		exp := float64(totalObs) * (weights[i] / totalW)
		res.Expected[i] = round4(exp)
		if exp > 0 {
			diff := float64(observed[i]) - exp
			chiSq += (diff * diff) / exp
		}
	}
	df := float64(len(observed) - 1)
	pVal := 1.0 - ChiSquaredCDF(chiSq, df)
	if pVal < 0 {
		pVal = 0
	}
	if pVal > 1 {
		pVal = 1
	}
	res.ChiSq = round4(chiSq)
	res.PValue = pVal
	res.Mismatch = pVal < 0.001
	return res
}

// CompareBinomial computes Frequentist two-proportion Z-test + Bayesian Beta-Binomial probability.
func CompareBinomial(variantKey string, nCtrl, xCtrl, nVar, xVar int64, alpha float64, decreaseIsGood bool) VariantComparison {
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	c := VariantComparison{
		VariantKey:          variantKey,
		Users:               nVar,
		Conversions:         xVar,
		PValue:              1.0,
		ChanceToBeatControl: 0.5,
	}
	if nCtrl <= 0 || nVar <= 0 {
		return c
	}

	pCtrl := float64(xCtrl) / float64(nCtrl)
	pVar := float64(xVar) / float64(nVar)
	c.ControlRateOrMean = pCtrl
	c.RateOrMean = pVar
	c.Variance = pVar * (1 - pVar)
	diff := pVar - pCtrl
	c.AbsoluteDiff = diff
	if pCtrl > 0 {
		c.RelativeLiftPct = round2((diff / pCtrl) * 100.0)
	}

	// Pooled Z-test for p-value.
	pPool := float64(xCtrl+xVar) / float64(nCtrl+nVar)
	sePool := math.Sqrt(pPool * (1 - pPool) * (1/float64(nCtrl) + 1/float64(nVar)))
	if sePool > 0 {
		z := diff / sePool
		c.Statistic = round4(z)
		c.PValue = 2.0 * (1.0 - StandardNormalCDF(math.Abs(z)))
		c.Significant = c.PValue < alpha
	}

	// Unpooled SE for confidence interval of the difference.
	zCrit := InverseNormalCDF(1.0 - alpha/2.0)
	seUnpooled := math.Sqrt((pCtrl*(1-pCtrl))/float64(nCtrl) + (pVar*(1-pVar))/float64(nVar))
	c.CILow = diff - zCrit*seUnpooled
	c.CIHigh = diff + zCrit*seUnpooled

	// Bayesian Beta-Binomial with weak uniform Beta(1, 1) prior.
	chance, loss := BayesianBetaBinomial(
		1.0+float64(xCtrl), 1.0+float64(nCtrl-xCtrl),
		1.0+float64(xVar), 1.0+float64(nVar-xVar),
		decreaseIsGood,
	)
	c.ChanceToBeatControl = round4(chance)
	c.ExpectedLoss = round6(loss)

	improved := diff > 0
	if decreaseIsGood {
		improved = diff < 0
	}
	c.IsWinner = (c.Significant && improved) || (c.ChanceToBeatControl >= 0.95 && nVar >= 30 && nCtrl >= 30)
	c.IsHarmful = (c.Significant && !improved) || (c.ChanceToBeatControl <= 0.05 && nVar >= 30 && nCtrl >= 30)
	return c
}

// CompareContinuous computes Welch's t-test + Bayesian Normal posterior approximation.
func CompareContinuous(
	variantKey string,
	nCtrl int64, sumCtrl, sumSqCtrl float64,
	nVar int64, sumVar, sumSqVar float64,
	alpha float64,
	decreaseIsGood bool,
) VariantComparison {
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	c := VariantComparison{
		VariantKey:          variantKey,
		Users:               nVar,
		PValue:              1.0,
		ChanceToBeatControl: 0.5,
	}
	if nCtrl <= 1 || nVar <= 1 {
		return c
	}

	mCtrl := sumCtrl / float64(nCtrl)
	mVar := sumVar / float64(nVar)
	vCtrl := sampleVariance(nCtrl, sumCtrl, sumSqCtrl)
	vVar := sampleVariance(nVar, sumVar, sumSqVar)

	c.ControlRateOrMean = mCtrl
	c.RateOrMean = mVar
	c.Variance = vVar
	diff := mVar - mCtrl
	c.AbsoluteDiff = diff
	if mCtrl != 0 {
		c.RelativeLiftPct = round2((diff / math.Abs(mCtrl)) * 100.0)
	}

	seSq := vCtrl/float64(nCtrl) + vVar/float64(nVar)
	se := math.Sqrt(seSq)
	if se > 0 {
		tStat := diff / se
		c.Statistic = round4(tStat)
		// Welch-Satterthwaite degrees of freedom.
		num := seSq * seSq
		den := math.Pow(vCtrl/float64(nCtrl), 2)/float64(nCtrl-1) + math.Pow(vVar/float64(nVar), 2)/float64(nVar-1)
		df := num / math.Max(den, 1e-12)
		if df < 1 {
			df = 1
		}
		c.PValue = twoTailedStudentTP(math.Abs(tStat), df)
		c.Significant = c.PValue < alpha
		zCrit := InverseNormalCDF(1.0 - alpha/2.0)
		c.CILow = diff - zCrit*se
		c.CIHigh = diff + zCrit*se

		// Bayesian Normal posterior: delta ~ N(diff, se^2).
		zBayes := diff / se
		if decreaseIsGood {
			zBayes = -zBayes
		}
		c.ChanceToBeatControl = round4(StandardNormalCDF(zBayes))
		// Expected loss = E[max(0, -delta)] for increaseIsGood.
		loss := se * (standardNormalPDF(zBayes) - zBayes*(1.0-StandardNormalCDF(zBayes)))
		if loss < 0 {
			loss = 0
		}
		c.ExpectedLoss = round6(loss)
	} else {
		if diff > 0 {
			c.ChanceToBeatControl = 1
		} else if diff < 0 {
			c.ChanceToBeatControl = 0
		}
		if decreaseIsGood {
			c.ChanceToBeatControl = 1 - c.ChanceToBeatControl
		}
	}

	improved := diff > 0
	if decreaseIsGood {
		improved = diff < 0
	}
	c.IsWinner = (c.Significant && improved) || (c.ChanceToBeatControl >= 0.95 && nVar >= 30 && nCtrl >= 30)
	c.IsHarmful = (c.Significant && !improved) || (c.ChanceToBeatControl <= 0.05 && nVar >= 30 && nCtrl >= 30)
	return c
}

// CompareRatio computes a delta-method Z-test and Normal posterior for ratio metrics R = sum(X) / sum(Y)
// where each unit contributes numerator X_i and denominator Y_i.
func CompareRatio(
	variantKey string,
	nCtrl int64, xCtrl, xSqCtrl, yCtrl, ySqCtrl, xyCtrl float64,
	nVar int64, xVar, xSqVar, yVar, ySqVar, xyVar float64,
	alpha float64,
	decreaseIsGood bool,
) VariantComparison {
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	c := VariantComparison{
		VariantKey:          variantKey,
		Users:               nVar,
		PValue:              1.0,
		ChanceToBeatControl: 0.5,
	}
	if yCtrl > 0 {
		c.ControlRateOrMean = xCtrl / yCtrl
	}
	if yVar > 0 {
		c.RateOrMean = xVar / yVar
	}
	if nCtrl <= 1 || nVar <= 1 || yCtrl <= 0 || yVar <= 0 {
		return c
	}

	rCtrl := c.ControlRateOrMean
	rVar := c.RateOrMean
	meanYCtrl := yCtrl / float64(nCtrl)
	meanYVar := yVar / float64(nVar)

	// Delta method: for Z_i = X_i - R*Y_i, sum(Z_i) = 0 identically, so
	// Var(R) ≈ sum((X_i - R*Y_i)^2) / ((n - 1) * n * meanY^2).
	vCtrl := ratioVariance(nCtrl, rCtrl, meanYCtrl, xSqCtrl, ySqCtrl, xyCtrl)
	vVar := ratioVariance(nVar, rVar, meanYVar, xSqVar, ySqVar, xyVar)

	c.ControlRateOrMean = rCtrl
	c.RateOrMean = rVar
	c.Variance = vVar * float64(nVar)
	diff := rVar - rCtrl
	c.AbsoluteDiff = diff
	if rCtrl != 0 {
		c.RelativeLiftPct = round2((diff / math.Abs(rCtrl)) * 100.0)
	}

	se := math.Sqrt(vCtrl + vVar)
	if se > 0 {
		z := diff / se
		c.Statistic = round4(z)
		c.PValue = 2.0 * (1.0 - StandardNormalCDF(math.Abs(z)))
		c.Significant = c.PValue < alpha
		zCrit := InverseNormalCDF(1.0 - alpha/2.0)
		c.CILow = diff - zCrit*se
		c.CIHigh = diff + zCrit*se

		zBayes := z
		if decreaseIsGood {
			zBayes = -zBayes
		}
		c.ChanceToBeatControl = round4(StandardNormalCDF(zBayes))
		loss := se * (standardNormalPDF(zBayes) - zBayes*(1.0-StandardNormalCDF(zBayes)))
		if loss < 0 {
			loss = 0
		}
		c.ExpectedLoss = round6(loss)
	} else {
		if diff > 0 {
			c.ChanceToBeatControl = 1
		} else if diff < 0 {
			c.ChanceToBeatControl = 0
		}
		if decreaseIsGood {
			c.ChanceToBeatControl = 1 - c.ChanceToBeatControl
		}
	}

	improved := diff > 0
	if decreaseIsGood {
		improved = diff < 0
	}
	c.IsWinner = (c.Significant && improved) || (c.ChanceToBeatControl >= 0.95 && nVar >= 30 && nCtrl >= 30)
	c.IsHarmful = (c.Significant && !improved) || (c.ChanceToBeatControl <= 0.05 && nVar >= 30 && nCtrl >= 30)
	return c
}

func ratioVariance(n int64, r, meanY, sumX2, sumY2, sumXY float64) float64 {
	if n <= 1 || meanY == 0 {
		return 0
	}
	zSq := sumX2 - 2*r*sumXY + r*r*sumY2
	if zSq < 0 {
		zSq = 0
	}
	nf := float64(n)
	return zSq / ((nf - 1) * nf * meanY * meanY)
}

// BayesianBetaBinomial computes P(p_var > p_ctrl) (or p_var < p_ctrl when decreaseIsGood)
// and expected loss using high-precision deterministic midpoint integration on the posterior.
func BayesianBetaBinomial(alphaC, betaC, alphaV, betaV float64, decreaseIsGood bool) (chance float64, expectedLoss float64) {
	// For large sample sizes use fast normal approximation (error < 1e-4).
	if alphaC+betaC > 2000 && alphaV+betaV > 2000 {
		mC := alphaC / (alphaC + betaC)
		vC := (alphaC * betaC) / (math.Pow(alphaC+betaC, 2) * (alphaC + betaC + 1))
		mV := alphaV / (alphaV + betaV)
		vV := (alphaV * betaV) / (math.Pow(alphaV+betaV, 2) * (alphaV + betaV + 1))
		se := math.Sqrt(vC + vV)
		if se <= 0 {
			return 0.5, 0
		}
		diff := mV - mC
		if decreaseIsGood {
			diff = -diff
		}
		z := diff / se
		p := StandardNormalCDF(z)
		loss := se * (standardNormalPDF(z) - z*(1.0-p))
		if loss < 0 {
			loss = 0
		}
		return p, loss
	}

	// Numerical integration: integrate over p_v in (0, 1) around posterior mass.
	meanV := alphaV / (alphaV + betaV)
	stdV := math.Sqrt((alphaV * betaV) / (math.Pow(alphaV+betaV, 2) * (alphaV + betaV + 1)))
	lo := math.Max(1e-6, meanV-6*stdV)
	hi := math.Min(1-1e-6, meanV+6*stdV)
	if hi <= lo {
		return 0.5, 0
	}

	const steps = 400
	dx := (hi - lo) / steps
	lgAB, _ := math.Lgamma(alphaV + betaV)
	lgA, _ := math.Lgamma(alphaV)
	lgB, _ := math.Lgamma(betaV)
	logNormV := lgAB - lgA - lgB
	normWeight := 0.0
	prob := 0.0
	loss := 0.0

	meanC := alphaC / (alphaC + betaC)

	for i := 0; i < steps; i++ {
		x := lo + (float64(i)+0.5)*dx
		logPDF := logNormV + (alphaV-1)*math.Log(x) + (betaV-1)*math.Log(1-x)
		pdf := math.Exp(logPDF)
		w := pdf * dx
		normWeight += w

		cdfC := regularizedBeta(x, alphaC, betaC) // P(p_c <= x)
		if !decreaseIsGood {
			prob += w * cdfC
			if meanC > x {
				// approximate conditional loss component
				loss += w * (meanC - x) * (1 - cdfC)
			}
		} else {
			prob += w * (1 - cdfC)
			if x > meanC {
				loss += w * (x - meanC) * cdfC
			}
		}
	}
	if normWeight > 0 {
		prob /= normWeight
		loss /= normWeight
	}
	if prob < 0 {
		prob = 0
	}
	if prob > 1 {
		prob = 1
	}
	return prob, loss
}

// SampleSizeBinomial calculates required sample size per variant for a two-sided Z-test.
func SampleSizeBinomial(baselineRate, mdeRelative, alpha, power float64) int64 {
	if baselineRate <= 0 || baselineRate >= 1 || mdeRelative <= 0 {
		return 0
	}
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	if power <= 0 || power >= 1 {
		power = 0.80
	}
	p1 := baselineRate
	p2 := baselineRate * (1.0 + mdeRelative)
	if p2 >= 1 {
		p2 = 0.999
	}
	delta := math.Abs(p2 - p1)
	if delta == 0 {
		return 0
	}
	zAlpha := InverseNormalCDF(1.0 - alpha/2.0)
	zBeta := InverseNormalCDF(power)
	pBar := (p1 + p2) / 2.0
	num := math.Pow(zAlpha*math.Sqrt(2*pBar*(1-pBar))+zBeta*math.Sqrt(p1*(1-p1)+p2*(1-p2)), 2)
	return int64(math.Ceil(num / (delta * delta)))
}

// SampleSizeContinuous calculates required sample size per variant for a continuous metric.
func SampleSizeContinuous(mean, stddev, mdeRelative, alpha, power float64) int64 {
	if mean == 0 || stddev <= 0 || mdeRelative <= 0 {
		return 0
	}
	if alpha <= 0 || alpha >= 1 {
		alpha = 0.05
	}
	if power <= 0 || power >= 1 {
		power = 0.80
	}
	delta := math.Abs(mean * mdeRelative)
	zAlpha := InverseNormalCDF(1.0 - alpha/2.0)
	zBeta := InverseNormalCDF(power)
	n := 2.0 * math.Pow((zAlpha+zBeta)*stddev/delta, 2)
	return int64(math.Ceil(n))
}

// --- Special math functions (zero dependencies) ---

func StandardNormalCDF(z float64) float64 {
	return 0.5 * math.Erfc(-z/math.Sqrt2)
}

func standardNormalPDF(z float64) float64 {
	return math.Exp(-0.5*z*z) / math.Sqrt(2*math.Pi)
}

// InverseNormalCDF implements Peter Acklam's rational approximation (error < 1.15e-9).
func InverseNormalCDF(p float64) float64 {
	if p <= 0 {
		return math.Inf(-1)
	}
	if p >= 1 {
		return math.Inf(1)
	}
	a := []float64{-3.969683028665376e+01, 2.209460984245205e+02, -2.759285104469687e+02, 1.383577518672690e+02, -3.066479806614716e+01, 2.506628277459239e+00}
	b := []float64{-5.447609879822406e+01, 1.615858368580409e+02, -1.556989798598866e+02, 6.680131188771972e+01, -1.328068155288572e+01}
	c := []float64{-7.784894002430293e-03, -3.223964580411365e-01, -2.400758277161838e+00, -2.549732539343734e+00, 4.374664141464968e+00, 2.938163982698783e+00}
	d := []float64{7.784695709041462e-03, 3.224671290700398e-01, 2.445134137142996e+00, 3.754408661907416e+00}

	plow := 0.02425
	phigh := 1 - plow
	var q, r float64
	if p < plow {
		q = math.Sqrt(-2 * math.Log(p))
		return (((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) /
			((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1)
	}
	if p <= phigh {
		q = p - 0.5
		r = q * q
		return (((((a[0]*r+a[1])*r+a[2])*r+a[3])*r+a[4])*r + a[5]) * q /
			(((((b[0]*r+b[1])*r+b[2])*r+b[3])*r+b[4])*r + 1)
	}
	q = math.Sqrt(-2 * math.Log(1-p))
	return -(((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) /
		((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1)
}

func ChiSquaredCDF(x, df float64) float64 {
	if x <= 0 || df <= 0 {
		return 0
	}
	return regularizedGammaP(df/2.0, x/2.0)
}

func regularizedGammaP(a, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x < a+1.0 {
		// Series expansion.
		lgA, _ := math.Lgamma(a)
		ap := a
		sum := 1.0 / a
		del := sum
		for n := 1; n <= 200; n++ {
			ap++
			del *= x / ap
			sum += del
			if math.Abs(del) < math.Abs(sum)*1e-12 {
				break
			}
		}
		return sum * math.Exp(-x+a*math.Log(x)-lgA)
	}
	// Continued fraction for Q = 1 - P.
	return 1.0 - regularizedGammaQCF(a, x)
}

func regularizedGammaQCF(a, x float64) float64 {
	lgA, _ := math.Lgamma(a)
	const fpMin = 1e-300
	b := x + 1.0 - a
	c := 1.0 / fpMin
	d := 1.0 / b
	h := d
	for i := 1; i <= 200; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2.0
		d = an*d + b
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = b + an/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1.0 / d
		del := d * c
		h *= del
		if math.Abs(del-1.0) < 1e-12 {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-lgA) * h
}

func twoTailedStudentTP(absT, df float64) float64 {
	if df <= 0 {
		return 1
	}
	x := df / (df + absT*absT)
	p := regularizedBeta(x, df/2.0, 0.5)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

func regularizedBeta(x, a, b float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	lgAB, _ := math.Lgamma(a + b)
	lgA, _ := math.Lgamma(a)
	lgB, _ := math.Lgamma(b)
	bt := math.Exp(lgAB - lgA - lgB + a*math.Log(x) + b*math.Log(1.0-x))
	if x < (a+1.0)/(a+b+2.0) {
		return bt * betaCF(a, b, x) / a
	}
	return 1.0 - bt*betaCF(b, a, 1.0-x)/b
}

func betaCF(a, b, x float64) float64 {
	const fpMin = 1e-300
	qab := a + b
	qap := a + 1.0
	qam := a - 1.0
	c := 1.0
	d := 1.0 - qab*x/qap
	if math.Abs(d) < fpMin {
		d = fpMin
	}
	d = 1.0 / d
	h := d
	for m := 1; m <= 200; m++ {
		mf := float64(m)
		m2 := 2.0 * mf
		aa := mf * (b - mf) * x / ((qam + m2) * (a + m2))
		d = 1.0 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1.0 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1.0 / d
		h *= d * c
		aa = -(a + mf) * (qab + mf) * x / ((a + m2) * (qap + m2))
		d = 1.0 + aa*d
		if math.Abs(d) < fpMin {
			d = fpMin
		}
		c = 1.0 + aa/c
		if math.Abs(c) < fpMin {
			c = fpMin
		}
		d = 1.0 / d
		del := d * c
		h *= del
		if math.Abs(del-1.0) < 1e-12 {
			break
		}
	}
	return h
}

func sampleVariance(n int64, sum, sumSq float64) float64 {
	if n <= 1 {
		return 0
	}
	nf := float64(n)
	v := (sumSq - (sum*sum)/nf) / (nf - 1)
	if v < 0 {
		return 0
	}
	return v
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
