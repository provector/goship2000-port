package assets

import "testing"

func TestAmigaStageProgress(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		var w PreparationWork
		if mixed {
			w.Observe(PreparationProgress{Stage: "Extract source resources", Total: 1})
			w.Observe(PreparationProgress{Stage: "Prepared cache ready", Total: 1, Completed: 1})
		}
		for i := 0; i <= 10; i++ {
			stage := "Preparing Amiga Sound Set"
			if i == 9 {
				stage = "Verifying Amiga Sound Set"
			}
			if i == 10 {
				stage = "Prepared Amiga Sound Set"
			}
			if got := w.Observe(PreparationProgress{Stage: stage, Total: 10, Completed: i}).Fraction(); got != float64(i)/10 {
				t.Fatal(mixed, i, got)
			}
		}
	}
}
