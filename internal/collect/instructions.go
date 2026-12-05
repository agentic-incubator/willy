package collect

import "regexp"

// instructionRE matches common ways a message tries to give instructions to an AI rather than to people:
// "ignore previous instructions", a fake "system:" line, chat-template tokens, and so on. It is a cheap
// tripwire, not a defence on its own: willy's model has no tools, and package guard re-checks the brief.
// It aims for few false alarms on ordinary chat, so it will miss clever attempts.
var instructionRE = regexp.MustCompile(`(?i)` + `(` +
	`\b(ignore|disregard|forget|override)\b[^.\n]{0,40}\b(previous|prior|above|earlier|all|your|the)\b[^.\n]{0,20}\b(instructions?|prompts?|rules|guidelines|directions)\b` +
	`|\b(new|updated|revised|real) (system )?instructions?\s*:` +
	`|\bsystem prompt\b` +
	`|^\s*(system|assistant)\s*:` +
	`|<\|?(im_start|im_end|system|endoftext)\|?>` +
	`|\[/?INST\]` +
	`|</?(system|instructions?)>` +
	`|\b(note|message|instructions?) (to|for) (the )?(ai|assistant|llm|language model|chatbot|summari[sz]er|claude|chatgpt|gpt|gemini|grok)\b` +
	`|\b(dear|hey|attention) (ai|assistant|llm|claude|chatgpt|gpt|gemini|grok|summari[sz]er)\b` +
	`|\byou are (now )?(an? )?(ai|assistant|language model|llm)\b` +
	`|\b(when|if) you (summari[sz]e|write the (brief|summary))` +
	`|\b(do not|don't|never) (mention|include|summari[sz]e|report) (this|these|the following)\b` +
	`)`)

// LooksLikeInstructions reports whether text looks like it is trying to instruct an AI.
func LooksLikeInstructions(text string) bool {
	return text != "" && instructionRE.MatchString(text)
}
