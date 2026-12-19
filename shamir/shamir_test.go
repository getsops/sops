package shamir

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
)

func TestSplit_invalid(t *testing.T) {
	secret := []byte("test")

	if _, err := Split(secret, 0, 0); err == nil {
		t.Fatalf("expect error")
	}

	if _, err := Split(secret, 2, 3); err == nil {
		t.Fatalf("expect error")
	}

	if _, err := Split(secret, 1000, 3); err == nil {
		t.Fatalf("expect error")
	}

	if _, err := Split(secret, 10, 1); err == nil {
		t.Fatalf("expect error")
	}

	if _, err := Split(nil, 3, 2); err == nil {
		t.Fatalf("expect error")
	}
}

func TestSplit(t *testing.T) {
	secret := []byte("test")

	out, err := Split(secret, 5, 3)
	if err != nil {
		t.Fatalf("err: %v", err)
	}

	if len(out) != 5 {
		t.Fatalf("bad: %v", out)
	}

	for _, share := range out {
		if len(share) != len(secret)+1 {
			t.Fatalf("bad: %v", out)
		}
	}
}

func TestSplit_randomError(t *testing.T) {
	random := failingReader{err: errors.New("no entropy")}

	if _, err := split(random, []byte("test"), 3, 2); !errors.Is(err, random.err) {
		t.Fatalf("expect error wrapping %v, got %v", random.err, err)
	}
}

func TestSplitCombine_everyAuthorizedSubset(t *testing.T) {
	secret := []byte("test")

	for parts := 2; parts <= 6; parts++ {
		for threshold := 2; threshold <= parts; threshold++ {
			out, err := Split(secret, parts, threshold)
			if err != nil {
				t.Fatalf("Split(%d, %d): %v", parts, threshold, err)
			}

			for size := threshold; size <= parts; size++ {
				for _, subset := range subsets(out, size) {
					recomb, err := Combine(subset)
					if err != nil {
						t.Fatalf("Combine(%d of %d, threshold %d): %v", size, parts, threshold, err)
					}
					if !bytes.Equal(recomb, secret) {
						t.Fatalf("Combine(%d of %d, threshold %d): got %v, want %v", size, parts, threshold, recomb, secret)
					}
				}
			}
		}
	}
}

func TestCombine_invalid(t *testing.T) {
	// Not enough parts
	if _, err := Combine(nil); err == nil {
		t.Fatalf("should err")
	}

	// Mismatch in length
	parts := [][]byte{
		[]byte("foo"),
		[]byte("ba"),
	}
	if _, err := Combine(parts); err == nil {
		t.Fatalf("should err")
	}

	//Too short
	parts = [][]byte{
		[]byte("f"),
		[]byte("b"),
	}
	if _, err := Combine(parts); err == nil {
		t.Fatalf("should err")
	}

	parts = [][]byte{
		[]byte("foo"),
		[]byte("foo"),
	}
	if _, err := Combine(parts); err == nil {
		t.Fatalf("should err")
	}
}

func TestCombine(t *testing.T) {
	secret := []byte("test")

	out, err := Split(secret, 5, 3)
	if err != nil {
		t.Fatalf("err: %v", err)
	}

	// There is 5*4*3 possible choices,
	// we will just brute force try them all
	for i := 0; i < 5; i++ {
		for j := 0; j < 5; j++ {
			if j == i {
				continue
			}
			for k := 0; k < 5; k++ {
				if k == i || k == j {
					continue
				}
				parts := [][]byte{out[i], out[j], out[k]}
				recomb, err := Combine(parts)
				if err != nil {
					t.Fatalf("err: %v", err)
				}

				if !bytes.Equal(recomb, secret) {
					t.Errorf("parts: (i:%d, j:%d, k:%d) %v", i, j, k, parts)
					t.Fatalf("bad: %v %v", recomb, secret)
				}
			}
		}
	}
}

func TestField_MulDivSmoke(t *testing.T) {
	for a := range 256 {
		for b := range 256 {
			if b == 0 {
				if out := mult(uint8(a), uint8(b)); out != 0 {
					t.Fatalf("Bad: %v * %v = %v 0", a, b, out)
				}
			} else {
				if out := div(mult(uint8(a), uint8(b)), uint8(b)); out != uint8(a) {
					t.Fatalf("Bad: (%v * %v) / %v = %v %v", a, b, b, out, a)
				}
			}
		}
	}
}

func TestField_Add(t *testing.T) {
	if out := add(16, 16); out != 0 {
		t.Fatalf("Bad: %v 16", out)
	}

	if out := add(3, 4); out != 7 {
		t.Fatalf("Bad: %v 7", out)
	}
}

func TestField_Mult(t *testing.T) {
	if out := mult(3, 7); out != 9 {
		t.Fatalf("Bad: %v 9", out)
	}

	if out := mult(3, 0); out != 0 {
		t.Fatalf("Bad: %v 0", out)
	}

	if out := mult(0, 3); out != 0 {
		t.Fatalf("Bad: %v 0", out)
	}
}

func TestField_Divide(t *testing.T) {
	if out := div(0, 7); out != 0 {
		t.Fatalf("Bad: %v 0", out)
	}

	if out := div(3, 3); out != 1 {
		t.Fatalf("Bad: %v 1", out)
	}

	if out := div(6, 3); out != 2 {
		t.Fatalf("Bad: %v 2", out)
	}
}

func TestField_DivideByZero(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("expect panic")
		}
	}()

	div(1, 0)
}

func TestPolynomial_Random(t *testing.T) {
	p, err := makePolynomial(rand.Reader, 42, 2)
	if err != nil {
		t.Fatalf("err: %v", err)
	}

	if p.coefficients[0] != 42 {
		t.Fatalf("bad: %v", p.coefficients)
	}
}

func TestPolynomial_RandomError(t *testing.T) {
	random := failingReader{err: errors.New("no entropy")}

	if _, err := makePolynomial(random, 42, 2); !errors.Is(err, random.err) {
		t.Fatalf("expect error %v, got %v", random.err, err)
	}
}

func TestPolynomial_Eval(t *testing.T) {
	p, err := makePolynomial(rand.Reader, 42, 1)
	if err != nil {
		t.Fatalf("err: %v", err)
	}

	if out := p.evaluate(0); out != 42 {
		t.Fatalf("bad: %v", out)
	}

	out := p.evaluate(1)
	exp := add(42, mult(1, p.coefficients[1]))
	if out != exp {
		t.Fatalf("bad: %v %v %v", out, exp, p.coefficients)
	}
}

func TestInterpolate_Rand(t *testing.T) {
	for i := 0; i < 256; i++ {
		p, err := makePolynomial(rand.Reader, uint8(i), 2)
		if err != nil {
			t.Fatalf("err: %v", err)
		}

		xVals := []uint8{1, 2, 3}
		yVals := []uint8{p.evaluate(1), p.evaluate(2), p.evaluate(3)}
		out := interpolatePolynomial(xVals, yVals, 0)
		if out != uint8(i) {
			t.Fatalf("Bad: %v %d", out, i)
		}
	}
}

// failingReader is an io.Reader that always fails with err.
type failingReader struct {
	err error
}

func (r failingReader) Read([]byte) (int, error) {
	return 0, r.err
}

// subsets returns every subset of parts with exactly size elements.
func subsets(parts [][]byte, size int) [][][]byte {
	if size == 0 {
		return [][][]byte{{}}
	}
	if len(parts) < size {
		return nil
	}

	var out [][][]byte
	for _, rest := range subsets(parts[1:], size-1) {
		out = append(out, append([][]byte{parts[0]}, rest...))
	}
	return append(out, subsets(parts[1:], size)...)
}
