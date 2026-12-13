package main

func isResultAdvancePressed() bool {
	return isConfirmKeyPressed() || len(justPressedTouchPoints()) > 0
}
