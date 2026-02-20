package mmr

import (
	"math"
)

const (
	scaleFactor = 173.7178
	pi          = 3.14159265359
)

func phiToSigma(phi float64) float64 {
	return phi / scaleFactor
}

func sigmaToPhi(sigma float64) float64 {
	return sigma * scaleFactor
}

func g(phi float64) float64 {
	return 1.0 / math.Sqrt(1.0+3.0*phi*phi/(math.Pi*math.Pi))
}

func E(mu, muj, phij float64) float64 {
	return 1.0 / (1.0 + math.Exp(-g(phij)*(mu-muj)))
}

type Glicko2Player struct {
	Mu         float64
	Phi        float64
	Sigma      float64
	Volatility float64
}

func NewGlicko2Player(rating, rd, volatility float64) *Glicko2Player {
	return &Glicko2Player{
		Mu:         (rating - 1500) / scaleFactor,
		Phi:        rd / scaleFactor,
		Sigma:      volatility,
		Volatility: volatility,
	}
}

func (p *Glicko2Player) ToRating() (float64, float64) {
	rating := p.Mu*scaleFactor + 1500
	rd := p.Phi * scaleFactor
	return rating, rd
}

func (p *Glicko2Player) Update(opponents []*Glicko2Opponent) {
	if len(opponents) == 0 {
		p.Phi = math.Sqrt(p.Phi*p.Phi + p.Volatility*p.Volatility)
		return
	}

	v := 0.0
	for _, opp := range opponents {
		gPhi := g(opp.Phi)
		e := E(p.Mu, opp.Mu, opp.Phi)
		v += gPhi * gPhi * e * (1 - e)
	}
	v = 1.0 / v

	delta := 0.0
	for _, opp := range opponents {
		gPhi := g(opp.Phi)
		e := E(p.Mu, opp.Mu, opp.Phi)
		delta += gPhi * (opp.Score - e)
	}
	delta *= v

	a := math.Log(p.Volatility * p.Volatility)
	tau := 0.5

	x := a
	xPrev := 0.0

	for i := 0; i < 100; i++ {
		eX := math.Exp(x)
		d := p.Phi*p.Phi + v + eX
		h := -(x-a)/(tau*tau) - 0.5*eX/d + 0.5*eX*math.Pow(delta/d, 2)
		hPrime := -1.0/(tau*tau) - 0.5*eX*(p.Phi*p.Phi+v)/(d*d) + 0.5*delta*delta*eX*(p.Phi*p.Phi+v-eX)/(d*d*d)

		xPrev = x
		x = x - h/hPrime

		if math.Abs(x-xPrev) < 0.000001 {
			break
		}
	}

	newVolatility := math.Exp(x / 2)

	phiStar := math.Sqrt(p.Phi*p.Phi + newVolatility*newVolatility)

	p.Mu = p.Mu + phiStar*phiStar*delta/v
	p.Phi = 1.0 / math.Sqrt(1.0/(phiStar*phiStar)+1.0/v)
	p.Volatility = newVolatility
}

type Glicko2Opponent struct {
	Mu    float64
	Phi   float64
	Score float64
}

func CalculateGlicko2Team(
	teamRatings []float64,
	teamRDs []float64,
	teamVolatilities []float64,
	opponentTeamRatings []float64,
	opponentTeamRDs []float64,
	won bool,
) ([]float64, []float64, []float64) {
	teamAvgMu := 0.0
	for _, r := range teamRatings {
		teamAvgMu += (r - 1500) / scaleFactor
	}
	teamAvgMu /= float64(len(teamRatings))

	opponentAvgMu := 0.0
	for _, r := range opponentTeamRatings {
		opponentAvgMu += (r - 1500) / scaleFactor
	}
	opponentAvgMu /= float64(len(opponentTeamRatings))

	opponentAvgPhi := 0.0
	for _, rd := range opponentTeamRDs {
		opponentAvgPhi += rd / scaleFactor
	}
	opponentAvgPhi /= float64(len(opponentTeamRDs))

	score := 0.5
	if won {
		score = 1.0
	} else {
		score = 0.0
	}

	newRatings := make([]float64, len(teamRatings))
	newRDs := make([]float64, len(teamRatings))
	newVolatilities := make([]float64, len(teamVolatilities))

	for i := range teamRatings {
		player := NewGlicko2Player(teamRatings[i], teamRDs[i], teamVolatilities[i])

		opponent := &Glicko2Opponent{
			Mu:    opponentAvgMu,
			Phi:   opponentAvgPhi,
			Score: score,
		}

		player.Update([]*Glicko2Opponent{opponent})

		rating, rd := player.ToRating()
		newRatings[i] = rating
		newRDs[i] = rd
		newVolatilities[i] = player.Volatility
	}

	return newRatings, newRDs, newVolatilities
}
