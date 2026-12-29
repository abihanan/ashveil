package commands

import "testing"

func TestRollRob(t *testing.T) {
	win := RollRob(400, 100, 10, 20)
	if !win.Success || win.Amount != 80 {
		t.Errorf("win = %+v, mau Success=true Amount=80", win)
	}

	lose := RollRob(400, 200, 55, 20)
	if lose.Success || lose.Amount != 30 {
		t.Errorf("lose = %+v, mau Success=false Amount=30", lose)
	}

	loseCap := RollRob(400, 10000, 99, 20)
	if loseCap.Success || loseCap.Amount != 250 {
		t.Errorf("loseCap = %+v, mau Amount=250", loseCap)
	}
}
