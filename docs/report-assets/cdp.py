# 极简 CDP 客户端：只用标准库驱动 Edge 无头浏览器，用于报告截图
# 提供 navigate / eval / click / screenshot 四个动作，帧解析仅覆盖文本消息
import base64
import json
import os
import socket
import struct
import subprocess
import time
import urllib.request

EDGE = r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
PORT = 9333
PROFILE = os.path.join(os.environ.get("TEMP", "."), "rpt-edge-profile")


class WS:
    def __init__(self, url):
        rest = url.split("://", 1)[1]
        hostport, path = rest.split("/", 1)
        host, port = hostport.split(":")
        self.sock = socket.create_connection((host, int(port)), timeout=15)
        key = base64.b64encode(os.urandom(16)).decode()
        req = (
            f"GET /{path} HTTP/1.1\r\nHost: {hostport}\r\nUpgrade: websocket\r\n"
            f"Connection: Upgrade\r\nSec-WebSocket-Key: {key}\r\n"
            "Sec-WebSocket-Version: 13\r\n\r\n"
        )
        self.sock.sendall(req.encode())
        buf = b""
        while b"\r\n\r\n" not in buf:
            buf += self.sock.recv(4096)
        head, self.buf = buf.split(b"\r\n\r\n", 1)

    def send(self, payload):
        data = payload.encode()
        header = bytearray([0x81])
        n = len(data)
        if n < 126:
            header.append(0x80 | n)
        elif n < 65536:
            header.append(0x80 | 126)
            header += struct.pack(">H", n)
        else:
            header.append(0x80 | 127)
            header += struct.pack(">Q", n)
        mask = os.urandom(4)
        header += mask
        masked = bytes(b ^ mask[i % 4] for i, b in enumerate(data))
        self.sock.sendall(bytes(header) + masked)

    def _read(self, n):
        while len(self.buf) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise ConnectionError("closed")
            self.buf += chunk
        out, self.buf = self.buf[:n], self.buf[n:]
        return out

    def recv(self):
        while True:
            b1, b2 = self._read(2)
            ln = b2 & 0x7F
            if ln == 126:
                ln = struct.unpack(">H", self._read(2))[0]
            elif ln == 127:
                ln = struct.unpack(">Q", self._read(8))[0]
            payload = self._read(ln)
            if b1 & 0x0F == 1:
                return payload.decode()

    def wait(self, msg_id, timeout=20):
        end = time.time() + timeout
        while time.time() < end:
            self.sock.settimeout(max(0.5, end - time.time()))
            msg = json.loads(self.recv())
            if msg.get("id") == msg_id:
                if "error" in msg:
                    raise RuntimeError(msg["error"])
                return msg.get("result", {})
        raise TimeoutError(str(msg_id))


class Browser:
    def __init__(self, width=1600, height=950):
        self.proc = subprocess.Popen([
            EDGE, "--headless=new", f"--remote-debugging-port={PORT}",
            f"--user-data-dir={PROFILE}", f"--window-size={width},{height}",
            "--hide-scrollbars", "--force-device-scale-factor=1",
            "--no-first-run", "--no-default-browser-check", "about:blank",
        ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        ws_url = None
        for _ in range(40):
            try:
                data = json.load(urllib.request.urlopen("http://127.0.0.1:%d/json/list" % PORT))
                for t in data:
                    if t["type"] == "page":
                        ws_url = t["webSocketDebuggerUrl"]
                        break
                if ws_url:
                    break
            except Exception:
                time.sleep(0.25)
        if not ws_url:
            raise RuntimeError("edge devtools not ready")
        self.ws = WS(ws_url)
        self.n = 0
        self.call("Page.enable")
        self.call("Runtime.enable")
        self.call("Emulation.setDeviceMetricsOverride", {
            "width": width, "height": height, "deviceScaleFactor": 1, "mobile": False,
        })

    def call(self, method, params=None):
        self.n += 1
        self.ws.send(json.dumps({"id": self.n, "method": method, "params": params or {}}))
        return self.ws.wait(self.n)

    def goto(self, url, wait=2.0):
        self.call("Page.navigate", {"url": url})
        time.sleep(wait)

    def eval(self, expr):
        r = self.call("Runtime.evaluate", {"expression": expr, "awaitPromise": True,
                                           "returnByValue": True})
        return r.get("result", {}).get("value")

    def click(self, selector):
        js = (
            "(function(){var el=document.querySelector(%s);if(!el)return 'missing';"
            "el.scrollIntoView({block:'center'});el.click();return 'ok';})()"
            % json.dumps(selector)
        )
        return self.eval(js)

    def type_into(self, selector, text):
        self.eval(
            "(function(){var el=document.querySelector(%s);el.focus();"
            "el.value=%s;el.dispatchEvent(new Event('input',{bubbles:true}));"
            "el.dispatchEvent(new Event('change',{bubbles:true}));})()"
            % (json.dumps(selector), json.dumps(text))
        )

    def shot(self, path, full=False):
        params = {"format": "png", "captureBeyondViewport": bool(full)}
        r = self.call("Page.captureScreenshot", params)
        data = base64.b64decode(r["data"])
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as f:
            f.write(data)
        return path

    def close(self):
        try:
            self.call("Browser.close")
        except Exception:
            pass
        self.proc.terminate()


if __name__ == "__main__":
    b = Browser()
    b.goto("http://localhost:5173/", 3)
    print("title:", b.eval("document.title"))
    print("cards:", b.eval("document.querySelectorAll('.window-card').length"))
    print(b.shot(os.path.join(os.path.dirname(os.path.abspath(__file__)), "shots", "_probe.png")))
    b.close()
