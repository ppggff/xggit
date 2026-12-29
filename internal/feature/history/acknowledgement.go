package history

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
	"xggit/internal/operation"
)

// Native command acknowledgements are sealed value notifications, not a
// pending action queue. Verification never publishes business state or replays.
type Acknowledgements struct{ key string }

func (a *Acknowledgements) seal(source, kind string, value any) string {
	if a.key == "" {
		a.key = operation.Token()
	}
	raw, _ := json.Marshal(struct {
		Source, Kind string
		Value        any
	}{source, kind, value})
	mac := hmac.New(sha256.New, []byte(a.key))
	mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}
func (a *Acknowledgements) SignMenu(source string, result historycommand.Result) historycommand.Result {
	result.Proof = ""
	result.Proof = a.seal(source, "menu", result)
	return result
}
func (a *Acknowledgements) VerifyMenu(source string, result historycommand.Result) bool {
	proof := result.Proof
	if a.key == "" {
		return false
	}
	result.Proof = ""
	return proof != "" && hmac.Equal([]byte(proof), []byte(a.seal(source, "menu", result)))
}

func (a *Acknowledgements) Selection(source string, intent historyview.Selection, result historycommand.SelectionResult) historycommand.SelectionResult {
	result.Proposal = cmdkernel.Key(intent)
	result.Proof = ""
	result.Proof = a.seal(source, "selection", result)
	return result
}
func (a *Acknowledgements) VerifySelection(source string, intent historyview.Selection, result historycommand.SelectionResult) error {
	proof := result.Proof
	if a.key == "" {
		return fmt.Errorf("历史原生选择缺少原执行确认")
	}
	plain := result
	plain.Proof = ""
	if result.Sequence != intent.Sequence || result.Proposal != cmdkernel.Key(intent) || proof == "" || !hmac.Equal([]byte(proof), []byte(a.seal(source, "selection", plain))) {
		return fmt.Errorf("历史原生选择确认不属于原执行")
	}
	return nil
}

// SelectionReceipt only acknowledges the effect that actually reached this
// page. It never updates the projection or schedules a second selection.
func SelectionReceipt(sequence uint64, executed cmdexec.Result, selected func() string, current func() bool) historycommand.SelectionResult {
	result := historycommand.SelectionResult{Sequence: sequence}
	result.RequestID = executed.RequestID
	for _, receipt := range executed.Receipts {
		for _, effect := range receipt.Effects {
			if effect.Kind == "history.selection.applied" && effect.After.SelectionKey == selected() && current() {
				result.Accepted = true
			}
		}
	}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}

	return result
}
