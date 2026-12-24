package auth

import "strings"

// commonPasswords is a small built-in list of very frequently used passwords of 8+ characters (no network
// download). It is NOT a breached-password check: it only stops the most obvious choices. Checking against a
// full breach corpus (for example by k-anonymity range queries) would send data to a third party and needs the
// owner's decision.
var commonPasswords = map[string]struct{}{}

func init() {
	for _, p := range strings.Fields(`password password1 password12 password123 passw0rd p@ssw0rd p@ssword
		12345678 123456789 1234567890 11111111 00000000 12341234 87654321 123123123 987654321 qwertyui qwerty123
		qwertyuiop qwerty12 1q2w3e4r 1q2w3e4r5t 1qaz2wsx zaq12wsx asdfghjk asdfghjkl zxcvbnm1 iloveyou iloveyou1
		abc12345 abcd1234 abcdefgh letmein1 welcome1 welcome123 admin123 administrator changeme changeme1
		monkey123 dragon123 football1 baseball1 superman master123 sunshine princess1 trustno1 starwars
		campusos campusos1 campusos123 student123 college123 university india123 india@123 pass@123 pass@1234`) {
		commonPasswords[p] = struct{}{}
	}
}

func isCommonPassword(p string) bool {
	_, bad := commonPasswords[strings.ToLower(strings.TrimSpace(p))]
	return bad
}
