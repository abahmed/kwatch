package compose

// historySentences say how often the failure was seen in the last 30
// days, and in Pro what closed it last time: "Seen 3 times in the last
// 30 days. Last fixed by alice, rollback to revision 13 (2d ago)." An
// update does not repeat it (noteSentences never asks for it).
func historySentences(f caseFacts) []sentence {
	r := f.p.RecurrenceAt(f.now)
	text := r.Sentence(f.now, !f.community)
	if text == "" {
		return nil
	}
	return []sentence{{part: partHistory, text: text}}
}
