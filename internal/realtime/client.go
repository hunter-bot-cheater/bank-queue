// Package realtime 管理 WebSocket 连接与广播。
// 它只做连接登记与消息投递，不写任何排队业务规则。
package realtime

import (
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// 读写超时与缓冲取自 gorilla 官方示例。
// pingPeriod 必须小于 pongWait，否则正常空闲连接会被误判掉线。
const (
	writeWait      = 10 * time.Second
	pongWait       = 40 * time.Second
	pingPeriod     = (pongWait * 5) / 8
	maxMessageSize = 1024
	sendBuffer     = 16
)

// Client 是一条 WebSocket 连接。
// 读写各占一个 goroutine，send 是两者之间唯一的传递通道。
//
//	gorilla 不允许并发写，所有出站消息都经 send 交给 WriteLoop 统一写出。
type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	userID uint

	send   chan []byte
	closed chan struct{}
	once   sync.Once
}

// NewClient 在握手成功后创建连接，userID 为 0 表示游客。
// send 带缓冲，慢客户端写满后由 Hub 主动断开。
func NewClient(hub *Hub, conn *websocket.Conn, userID uint) *Client {
	return &Client{
		hub:    hub,
		conn:   conn,
		userID: userID,
		send:   make(chan []byte, sendBuffer),
		closed: make(chan struct{}),
	}
}

// Send 把消息序列化后放进发件箱，缓冲区满时返回 false。
// 返回 true 只代表消息已入队，不代表已经写进 socket。
// 序列化失败返回 true：这类错误重试也不会成功，断开连接没有意义。
func (c *Client) Send(message any) bool {
	// 连接已关闭时直接返回失败，让定时推送的 goroutine 能及时退出。
	select {
	case <-c.closed:
		return false
	default:
	}
	data, err := json.Marshal(message)
	if err != nil {
		slog.Error("marshal push message", "error", err)
		return true
	}
	select {
	case c.send <- data:
		return true
	default:
		return false
	}
}

// Done 返回只读的关闭信号，供定时推送等协程监听连接是否还活着。
func (c *Client) Done() <-chan struct{} {
	return c.closed
}

// Close 幂等关闭，多个路径同时触发时不会重复关闭 channel。
// 重复 close 同一个 channel 会让进程直接 panic。
func (c *Client) Close() {
	c.once.Do(func() {
		close(c.closed)
		if c.conn != nil {
			if err := c.conn.Close(); err != nil {
				slog.Warn("close websocket", "error", err)
			}
		}
	})
}

// WriteLoop 是唯一写连接的地方，同时负责 Ping 与应用层心跳。
// 应用层心跳是给前端用的：浏览器无法感知控制帧 Ping，只能靠这条文本判断连接活着。
func (c *Client) WriteLoop() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.Close()
	}()

	for {
		select {
		case data := <-c.send:
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		case <-ticker.C:
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"ping","data":{}}`)); err != nil {
				return
			}
		case <-c.closed:
			return
		}
	}
}

// ReadLoop 持续读消息以接收 Pong 与关闭帧，读失败时注销连接。
func (c *Client) ReadLoop() {
	defer func() {
		c.hub.Unregister(c)
		c.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	if err := c.conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		return
	}
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	// 服务端不接收任何业务命令，读到的一切直接丢弃。
	// 唯一的副作用是刷新读超时，用来证明对端还活着。
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}
