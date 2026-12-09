package metrics

import (
	"math"
	"unsafe"
)

// ndcRange represents the normalized device coordinate range used for various scaling and projection calculations.
const ndcRange = 2.0

// cross calculates the cross product of two 3D vectors (a and b) and returns the resulting vector components.
func crossProduct(ax, ay, az, bx, by, bz float32) (float32, float32, float32) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

// normalize calculates the unit vector of the input vector (x, y, z) to normalize its magnitude to 1.
func normalize(x, y, z float32) (float32, float32, float32) {
	invLen := float32(1.0 / math.Sqrt(float64(x*x+y*y+z*z)))
	return x * invLen, y * invLen, z * invLen
}

// dot calculates the dot product of two 3D vectors defined by their components.
func dotProduct(ax, ay, az, bx, by, bz float32) float32 {
	return ax*bx + ay*by + az*bz
}

// MatrixMultiply4x4 multiplies two 4x4 matrices represented as flat arrays and returns the resulting matrix.
func MatrixMultiply4x4(a [16]float32, b [16]float32) [16]float32 {
	var out [16]float32
	for col := range 4 {
		for row := range 4 {
			sum := float32(0.0)
			for i := range 4 {
				sum += a[i*4+row] * b[col*4+i]
			}
			out[col*4+row] = sum
		}
	}
	return out
}

/*
// MatrixMultiply4x4Ptr multiplies two column-major 4x4 float32 matrices and writes the result to out.
// out, a, and b must point to at least 16 contiguous float32 values.
func MatrixMultiply4x4Ptr(out, a, b *float32) {
	pOut := unsafe.Pointer(out)
	pA := unsafe.Pointer(a)
	pB := unsafe.Pointer(b)

	for col := range uintptr(4) {
		colOffset := col * 4
		for row := range uintptr(4) {
			var sum float32
			for i := range uintptr(4) {
				aVal := *(*float32)(unsafe.AddWheel(pA, (i*4+row)*4))
				bVal := *(*float32)(unsafe.AddWheel(pB, (colOffset+i)*4))
				sum += aVal * bVal
			}
			*(*float32)(unsafe.AddWheel(pOut, (colOffset+row)*4)) = sum
		}
	}
}
*/

// MatrixMultiply4x4Ptr multiplies two column-major 4x4 float32 matrices and writes the result to out.
// out, a, and b must each point to at least 16 contiguous float32 values; out should not overlap a or b.
func MatrixMultiply4x4Ptr(out, a, b *float32) {
	o := unsafe.Slice(out, 16)
	pa := unsafe.Slice(a, 16)
	pb := unsafe.Slice(b, 16)
	var colOffset int
	var sum float32
	for col := range 4 {
		colOffset = col * 4
		for row := range 4 {
			sum = 0
			for i := range 4 {
				sum += pa[i*4+row] * pb[colOffset+i]
			}
			o[colOffset+row] = sum
		}
	}
}

// MatrixInverse4x4 computes the inverse of a 4x4 matrix represented as a 16-element float32 array in column-major order.
// Returns the inverted matrix and a boolean indicating success (true) or failure (false) if the determinant is zero.
func MatrixInverse4x4(m [16]float32) ([16]float32, bool) {
	var inv [16]float32
	if !MatrixInverse4x4Ptr(&inv, &m) {
		return [16]float32{}, false
	}
	return inv, true
}

// MatrixInverse4x4Ptr computes the inverse of matrix m directly into inv without copying 64-byte arrays.
func MatrixInverse4x4Ptr(inv, m *[16]float32) bool {
	var det float32

	inv[0] = m[5]*m[10]*m[15] - m[5]*m[11]*m[14] - m[9]*m[6]*m[15] + m[9]*m[7]*m[14] + m[13]*m[6]*m[11] - m[13]*m[7]*m[10]
	inv[4] = -m[4]*m[10]*m[15] + m[4]*m[11]*m[14] + m[8]*m[6]*m[15] - m[8]*m[7]*m[14] - m[12]*m[6]*m[11] + m[12]*m[7]*m[10]
	inv[8] = m[4]*m[9]*m[15] - m[4]*m[11]*m[13] - m[8]*m[5]*m[15] + m[8]*m[7]*m[13] + m[12]*m[5]*m[11] - m[12]*m[7]*m[9]
	inv[12] = -m[4]*m[9]*m[14] + m[4]*m[10]*m[13] + m[8]*m[5]*m[14] - m[8]*m[6]*m[13] - m[12]*m[5]*m[10] + m[12]*m[6]*m[9]
	inv[1] = -m[1]*m[10]*m[15] + m[1]*m[11]*m[14] + m[9]*m[2]*m[15] - m[9]*m[3]*m[14] - m[13]*m[2]*m[11] + m[13]*m[3]*m[10]
	inv[5] = m[0]*m[10]*m[15] - m[0]*m[11]*m[14] - m[8]*m[2]*m[15] + m[8]*m[3]*m[14] + m[12]*m[2]*m[11] - m[12]*m[3]*m[10]
	inv[9] = -m[0]*m[9]*m[15] + m[0]*m[11]*m[13] + m[8]*m[1]*m[15] - m[8]*m[3]*m[13] - m[12]*m[1]*m[11] + m[12]*m[3]*m[9]
	inv[13] = m[0]*m[9]*m[14] - m[0]*m[10]*m[13] - m[8]*m[1]*m[14] + m[8]*m[2]*m[13] + m[12]*m[1]*m[10] - m[12]*m[2]*m[9]
	inv[2] = m[1]*m[6]*m[15] - m[1]*m[7]*m[14] - m[5]*m[2]*m[15] + m[5]*m[3]*m[14] + m[13]*m[2]*m[7] - m[13]*m[3]*m[6]
	inv[6] = -m[0]*m[6]*m[15] + m[0]*m[7]*m[14] + m[4]*m[2]*m[15] - m[4]*m[3]*m[14] - m[12]*m[2]*m[7] + m[12]*m[3]*m[6]
	inv[10] = m[0]*m[5]*m[15] - m[0]*m[7]*m[13] - m[4]*m[1]*m[15] + m[4]*m[3]*m[13] + m[12]*m[1]*m[7] - m[12]*m[3]*m[5]
	inv[14] = -m[0]*m[5]*m[14] + m[0]*m[6]*m[13] + m[4]*m[1]*m[14] - m[4]*m[2]*m[13] - m[12]*m[1]*m[6] + m[12]*m[2]*m[5]
	inv[3] = -m[1]*m[6]*m[11] + m[1]*m[7]*m[10] + m[5]*m[2]*m[11] - m[5]*m[3]*m[10] - m[9]*m[2]*m[7] + m[9]*m[3]*m[6]
	inv[7] = m[0]*m[6]*m[11] - m[0]*m[7]*m[10] - m[4]*m[2]*m[11] + m[4]*m[3]*m[10] + m[8]*m[2]*m[7] - m[8]*m[3]*m[6]
	inv[11] = -m[0]*m[5]*m[11] + m[0]*m[7]*m[9] + m[4]*m[1]*m[11] - m[4]*m[3]*m[9] - m[8]*m[1]*m[7] + m[8]*m[3]*m[5]
	inv[15] = m[0]*m[5]*m[10] - m[0]*m[6]*m[9] - m[4]*m[1]*m[10] + m[4]*m[2]*m[9] + m[8]*m[1]*m[6] - m[8]*m[2]*m[5]

	det = m[0]*inv[0] + m[1]*inv[4] + m[2]*inv[8] + m[3]*inv[12]
	if det == 0 {
		*inv = [16]float32{}
		return false
	}
	invDet := 1.0 / det
	for i := range 16 {
		inv[i] *= invDet
	}
	return true
}
