package aabb

import "math"

func IntersectThreePlanes(p1, p2, p3 *Plane) (float64, float64, float64, bool) {
	c23x := p2.NormalY*p3.NormalZ - p2.NormalZ*p3.NormalY
	c23y := p2.NormalZ*p3.NormalX - p2.NormalX*p3.NormalZ
	c23z := p2.NormalX*p3.NormalY - p2.NormalY*p3.NormalX
	det := p1.NormalX*c23x + p1.NormalY*c23y + p1.NormalZ*c23z
	if math.Abs(det) < 1e-8 {
		return 0, 0, 0, false
	}
	c31x := p3.NormalY*p1.NormalZ - p3.NormalZ*p1.NormalY
	c31y := p3.NormalZ*p1.NormalX - p3.NormalX*p1.NormalZ
	c31z := p3.NormalX*p1.NormalY - p3.NormalY*p1.NormalX
	c12x := p1.NormalY*p2.NormalZ - p1.NormalZ*p2.NormalY
	c12y := p1.NormalZ*p2.NormalX - p1.NormalX*p2.NormalZ
	c12z := p1.NormalX*p2.NormalY - p1.NormalY*p2.NormalX

	invDet := 1.0 / det
	x := (-p1.D*c23x - p2.D*c31x - p3.D*c12x) * invDet
	y := (-p1.D*c23y - p2.D*c31y - p3.D*c12y) * invDet
	z := (-p1.D*c23z - p2.D*c31z - p3.D*c12z) * invDet
	if math.IsNaN(x) || math.IsNaN(y) || math.IsNaN(z) || math.IsInf(x, 0) || math.IsInf(y, 0) || math.IsInf(z, 0) {
		return 0, 0, 0, false
	}
	return x, y, z, true
}

// Plane rappresenta un piano matematico nello spazio 3D (Ax + By + Cz + D = 0).
type Plane struct {
	NormalX float64
	NormalY float64
	NormalZ float64
	D       float64
}

// NewPlane returns a new Plane with zero-valued coefficients.
func NewPlane() *Plane {
	return &Plane{}
}

// Update sets the plane coefficients and normalizes the resulting plane.
func (p *Plane) Update(nX, nY, nZ, d float64) {
	p.NormalX = nX
	p.NormalY = nY
	p.NormalZ = nZ
	p.D = d
	p.Normalize()
}

// Normalize normalizza il vettore normale del piano e aggiorna la distanza D.
func (p *Plane) Normalize() {
	lenSq := p.NormalX*p.NormalX + p.NormalY*p.NormalY + p.NormalZ*p.NormalZ
	if lenSq > 1e-24 {
		invMag := 1.0 / math.Sqrt(lenSq)
		p.NormalX *= invMag
		p.NormalY *= invMag
		p.NormalZ *= invMag
		p.D *= invMag
	}
}

// Disable resets the plane to a neutral always-pass state.
func (p *Plane) Disable() {
	p.NormalX = 0
	p.NormalY = 0
	p.NormalZ = 0
	p.D = 1
}
