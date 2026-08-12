package room

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/argad/party-maker/internal/proto"
)

// Проекция на роль — главный способ сломать игру, и ломается он молча:
// правильный ответ, уехавший на телефон игрока, никак себя не проявит,
// пока кто-нибудь не откроет devtools.

func projected(t *testing.T, f *fixture, role proto.Role) proto.State {
	t.Helper()
	return f.g.snapshot(f.now).Project(role)
}

// jsonOf сериализует снапшот так же, как это делает комната, — проверяем
// именно то, что уходит в сокет.
func jsonOf(t *testing.T, st proto.State) string {
	t.Helper()
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("сериализация: %v", err)
	}
	return string(b)
}

func TestPlayerNeverSeesAnswer(t *testing.T) {
	f := newFixture(t, 2, true)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.wantPhase(proto.PhaseJudging)

	body := jsonOf(t, projected(t, f, proto.RolePlayer))
	if strings.Contains(body, "ответ a1") {
		t.Fatalf("правильный ответ уехал игроку:\n%s", body)
	}

	st := projected(t, f, proto.RolePlayer)
	if st.Current.Answers != nil {
		t.Errorf("Answers для игрока = %v, ожидалось пусто", st.Current.Answers)
	}
	if st.Current.Reveal != nil {
		t.Errorf("Reveal для игрока = %v, ожидалось пусто", st.Current.Reveal)
	}
}

// Ведущему ответ нужен всегда: он по нему судит, в том числе на медийном
// вопросе, где на его телефоне ничего не показывается.
func TestHostSeesAnswerWhileJudging(t *testing.T) {
	f := newFixture(t, 2, true)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})

	st := projected(t, f, proto.RoleHost)
	if len(st.Current.Answers) == 0 {
		t.Fatal("ведущий не получил правильный ответ")
	}
}

// Экран — это телевизор: показать ответ раньше времени он не должен,
// поэтому сервер его туда и не отправляет.
func TestScreenGetsAnswerOnlyAtReveal(t *testing.T) {
	f := newFixture(t, 2, true)
	f.openQuestion()

	if st := projected(t, f, proto.RoleScreen); len(st.Current.Answers) != 0 {
		t.Error("экран получил ответ до раскрытия")
	}

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.host, proto.Command{T: proto.CmdJudge, Accept: true})
	f.wantPhase(proto.PhaseReveal)

	if st := projected(t, f, proto.RoleScreen); len(st.Current.Answers) == 0 {
		t.Error("экран не получил ответ в фазе раскрытия")
	}
}

// Медиа проигрывает только экран, поэтому ссылки на него на телефоны
// не уходят вовсе.
func TestMediaOnlyForScreen(t *testing.T) {
	f := newFixture(t, 2, true)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.host, proto.Command{T: proto.CmdJudge, Accept: true})
	f.wantPhase(proto.PhaseReveal)

	screen := projected(t, f, proto.RoleScreen)
	if !strings.Contains(jsonOf(t, screen), "/media/") {
		t.Fatal("экран не получил ссылку на медиа")
	}

	for _, role := range []proto.Role{proto.RolePlayer, proto.RoleHost} {
		body := jsonOf(t, projected(t, f, role))
		if strings.Contains(body, "/media/") {
			t.Errorf("роль %s получила ссылку на медиа:\n%s", role, body)
		}
	}
}

// Пока идёт окно апелляции, ответ ещё не раскрыт: вопрос может вернуться
// остальным, и знать правильный ответ им рано.
func TestAnswerHiddenDuringDisputeWindow(t *testing.T) {
	f := newFixture(t, 3, false)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "мимо"})
	f.wantPhase(proto.PhaseDispute)

	body := jsonOf(t, projected(t, f, proto.RolePlayer))
	if strings.Contains(body, "ответ a1") {
		t.Fatalf("правильный ответ уехал игроку в окне апелляции:\n%s", body)
	}
}

// А на голосовании — раскрыт: не зная правильного ответа, судить спорный
// невозможно. Ровно поэтому после апелляции вопрос закрывается.
func TestAnswerShownDuringDisputeVote(t *testing.T) {
	f := newFixture(t, 3, false)
	f.disputed()

	st := projected(t, f, proto.RolePlayer)
	if len(st.Current.Answers) == 0 {
		t.Fatal("игрок не получил правильный ответ для голосования по апелляции")
	}
}

// Содержимое ещё не открытых вопросов не покидает сервер ни для кого:
// в сетке только цена и признак «сыграно».
func TestGridCarriesNoQuestionContent(t *testing.T) {
	f := newFixture(t, 2, false)
	f.start()

	for _, role := range []proto.Role{proto.RoleScreen, proto.RolePlayer} {
		body := jsonOf(t, projected(t, f, role))
		for _, secret := range []string{"a1", "a2", "b1", "b2", "ответ"} {
			if strings.Contains(body, secret) {
				t.Errorf("роль %s: в сетке нашлось %q\n%s", role, secret, body)
			}
		}
	}
}

// Отчёт об импорте — служебная информация экрана, телефонам она не нужна.
func TestImportWarningsOnlyForScreen(t *testing.T) {
	f := newFixture(t, 2, false)
	f.g.pack.Warnings = []string{"битая ссылка на медиа"}
	f.start()

	if st := projected(t, f, proto.RoleScreen); len(st.Pack.Warnings) == 0 {
		t.Error("экран не получил предупреждения импорта")
	}
	if st := projected(t, f, proto.RolePlayer); len(st.Pack.Warnings) != 0 {
		t.Error("предупреждения импорта уехали игроку")
	}
}

// Клиент отсчитывает таймер от присланного остатка, а не от абсолютного
// времени: часы на телефоне могут идти как угодно.
func TestRemainingMSCountsDown(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()

	before := f.g.snapshot(f.now).RemainingMS
	f.now = f.now.Add(1000 * 1000 * 1000)
	after := f.g.snapshot(f.now).RemainingMS

	if before <= after {
		t.Errorf("остаток не уменьшился: было %d, стало %d", before, after)
	}
}
