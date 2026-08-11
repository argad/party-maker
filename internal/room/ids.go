package room

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
)

// codeAlphabet — без 0/O и 1/I: код читают с телевизора и набирают руками,
// когда камера не берёт QR.
const codeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

const codeLen = 6

// newCode возвращает код комнаты. 32^6 ≈ 10^9 вариантов — коллизии на живых
// комнатах маловероятны, но Registry всё равно проверяет занятость.
func newCode() string {
	b := make([]byte, codeLen)
	mustRand(b)

	var sb strings.Builder
	sb.Grow(codeLen)
	for _, v := range b {
		sb.WriteByte(codeAlphabet[int(v)%len(codeAlphabet)])
	}
	return sb.String()
}

// newToken — вся авторизация в комнате. Клиент кладёт его в localStorage
// и предъявляет при реконнекте.
func newToken() string {
	b := make([]byte, 24)
	mustRand(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// mustRand: отказ системного генератора случайных чисел — не та ситуация,
// в которой стоит продолжать раздавать токены.
func mustRand(b []byte) {
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand недоступен: " + err.Error())
	}
}
