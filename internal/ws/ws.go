// Package ws — транспорт: апгрейд соединения и две горутины на клиента.
//
// Здесь нет ни грамма игровой логики: readPump только кладёт команду в очередь
// комнаты, writePump только пишет в сокет. Игровое состояние живёт в комнате
// и трогается исключительно её горутиной.
package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/room"
)

const (
	// readLimit — команды крошечные; пак загружается по HTTP, а не сюда.
	readLimit = 64 << 10
	// pingEvery — телефон в спящем режиме отваливается, и это нормально:
	// человек вернётся по токену.
	pingEvery = 15 * time.Second
	// writeWait — сколько ждём отправки одного сообщения.
	writeWait = 10 * time.Second
)

// Handler отдаёт обработчик GET /ws?room=CODE.
func Handler(reg *room.Registry, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("room")
		rm, ok := reg.Get(code)
		if !ok {
			http.Error(w, "нет такой комнаты", http.StatusNotFound)
			return
		}

		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			CompressionMode: websocket.CompressionDisabled,
		})
		if err != nil {
			log.Warn("не удалось поднять websocket", "room", code, "err", err)
			return
		}
		conn.SetReadLimit(readLimit)

		serve(r.Context(), conn, rm, log.With("room", code))
	}
}

func serve(parent context.Context, conn *websocket.Conn, rm *room.Room, log *slog.Logger) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	client := room.NewClient()
	go writePump(ctx, conn, client)

	readPump(ctx, conn, rm, client, log)

	// Комната должна узнать об обрыве раньше, чем закроется соединение:
	// иначе место в игре повиснет занятым до таймаута.
	rm.Detach(client)
	client.Close()
}

// readPump переливает команды клиента в очередь комнаты. Ничего не решает
// и ничего не мутирует.
func readPump(ctx context.Context, conn *websocket.Conn, rm *room.Room, client *room.Client, log *slog.Logger) {
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}

		var cmd proto.Command
		if err := json.Unmarshal(data, &cmd); err != nil {
			log.Debug("нечитаемая команда", "err", err)
			continue
		}
		rm.Submit(client, cmd)
	}
}

// writePump пишет в сокет всё, что комната положила в очередь клиента,
// и поддерживает соединение пингами.
func writePump(ctx context.Context, conn *websocket.Conn, client *room.Client) {
	ticker := time.NewTicker(pingEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			conn.CloseNow()
			return

		case <-client.Done():
			// Комната отпустила клиента. В очереди может лежать причина
			// отказа — досылаем её, иначе человек увидит молчаливый обрыв.
			drain(ctx, conn, client)
			conn.Close(websocket.StatusNormalClosure, "")
			return

		case body := <-client.Out():
			if !write(ctx, conn, body) {
				conn.CloseNow()
				return
			}

		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, writeWait)
			err := conn.Ping(pingCtx)
			cancel()
			if err != nil {
				conn.CloseNow()
				return
			}
		}
	}
}

func drain(ctx context.Context, conn *websocket.Conn, client *room.Client) {
	for {
		select {
		case body := <-client.Out():
			if !write(ctx, conn, body) {
				return
			}
		default:
			return
		}
	}
}

func write(ctx context.Context, conn *websocket.Conn, body []byte) bool {
	writeCtx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageText, body) == nil
}
