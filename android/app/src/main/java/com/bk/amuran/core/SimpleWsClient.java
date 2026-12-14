package com.bk.amuran.core;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;
import java.util.Base64;
import java.util.Locale;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;

/**
 * Lightweight zero-dependency RFC 6455 WebSocket client supporting ws:// and wss:// (Tailscale, LAN, Cloudflare).
 */
public final class SimpleWsClient {

    public interface Listener {
        void onOpen(SimpleWsClient client);
        void onMessage(SimpleWsClient client, String text);
        void onClose(SimpleWsClient client, String reason);
    }

    private final URI uri;
    private final Listener listener;
    private Socket socket;
    private InputStream in;
    private OutputStream out;
    private volatile boolean closed = false;
    private final Object writeLock = new Object();
    private final SecureRandom rng = new SecureRandom();
    private ScheduledExecutorService pingScheduler;

    public SimpleWsClient(String url, Listener listener) {
        this.uri = URI.create(url);
        this.listener = listener;
    }

    public void connect(int timeoutMs) throws IOException {
        String scheme = uri.getScheme() != null ? uri.getScheme().toLowerCase(Locale.ROOT) : "ws";
        boolean tls = "wss".equals(scheme) || "https".equals(scheme);
        String host = uri.getHost();
        int port = uri.getPort();
        if (port <= 0) port = tls ? 443 : 80;

        Socket s = new Socket();
        s.connect(new InetSocketAddress(host, port), timeoutMs);
        s.setTcpNoDelay(true);
        if (tls) {
            SSLSocketFactory sf = (SSLSocketFactory) SSLSocketFactory.getDefault();
            SSLSocket ssl = (SSLSocket) sf.createSocket(s, host, port, true);
            ssl.startHandshake();
            s = ssl;
        }
        s.setSoTimeout(15000);
        this.socket = s;
        this.in = new BufferedInputStream(s.getInputStream(), 65536);
        this.out = s.getOutputStream();

        byte[] keyBytes = new byte[16];
        rng.nextBytes(keyBytes);
        String wsKey = Base64.getEncoder().encodeToString(keyBytes);
        String path = (uri.getRawPath() == null || uri.getRawPath().isEmpty()) ? "/" : uri.getRawPath();
        if (uri.getRawQuery() != null && !uri.getRawQuery().isEmpty()) {
            path = path + "?" + uri.getRawQuery();
        }
        String hostHdr = (port == 80 && !tls) || (port == 443 && tls) ? host : (host + ":" + port);

        String req = "GET " + path + " HTTP/1.1\r\n"
                + "Host: " + hostHdr + "\r\n"
                + "Upgrade: websocket\r\n"
                + "Connection: Upgrade\r\n"
                + "Sec-WebSocket-Key: " + wsKey + "\r\n"
                + "Sec-WebSocket-Version: 13\r\n"
                + "User-Agent: AMURAN-Android-Master/3.1\r\n\r\n";
        out.write(req.getBytes(StandardCharsets.US_ASCII));
        out.flush();

        String statusLine = readAsciiLine(in);
        if (statusLine == null || !statusLine.contains(" 101 ")) {
            close("HTTP upgrade failed: " + statusLine);
            throw new IOException("WebSocket upgrade failed: " + statusLine);
        }
        while (true) {
            String line = readAsciiLine(in);
            if (line == null || line.isEmpty()) break;
        }

        pingScheduler = Executors.newSingleThreadScheduledExecutor();
        pingScheduler.scheduleAtFixedRate(() -> {
            if (!closed) {
                try {
                    sendFrame(0x09, new byte[0]);
                } catch (IOException ex) {
                    close("ping_failed");
                }
            }
        }, 3, 3, TimeUnit.SECONDS);

        if (listener != null) listener.onOpen(this);

        Thread reader = new Thread(this::readLoop, "AmuranWsReader");
        reader.setDaemon(true);
        reader.start();
    }

    public boolean isOpen() {
        return !closed && socket != null && !socket.isClosed();
    }

    public void sendText(String text) throws IOException {
        sendFrame(0x01, text.getBytes(StandardCharsets.UTF_8));
    }

    public boolean tryPingNow() {
        if (!isOpen()) return false;
        try {
            sendFrame(0x09, new byte[0]);
            return true;
        } catch (IOException ex) {
            close("network_lost");
            return false;
        }
    }

    public void close(String reason) {
        if (closed) return;
        closed = true;
        if (pingScheduler != null) pingScheduler.shutdownNow();
        try { if (socket != null) socket.close(); } catch (IOException ignored) {}
        if (listener != null) listener.onClose(this, reason);
    }

    private void readLoop() {
        String closeReason = "closed";
        try {
            ByteArrayOutputStream fragBuf = new ByteArrayOutputStream();
            int fragOpcode = -1;
            while (!closed) {
                int b0 = in.read();
                if (b0 < 0) {
                    closeReason = "EOF";
                    break;
                }
                int b1 = in.read();
                if (b1 < 0) {
                    closeReason = "EOF";
                    break;
                }
                boolean fin = (b0 & 0x80) != 0;
                int opcode = b0 & 0x0F;
                boolean masked = (b1 & 0x80) != 0;
                long len = b1 & 0x7F;
                if (len == 126) {
                    len = ((readByte() & 0xFF) << 8) | (readByte() & 0xFF);
                } else if (len == 127) {
                    len = 0;
                    for (int i = 0; i < 8; i++) len = (len << 8) | (readByte() & 0xFF);
                }
                byte[] mask = null;
                if (masked) {
                    mask = readExact(4);
                }
                if (len < 0 || len > 16L * 1024L * 1024L) {
                    throw new IOException("WebSocket frame too large: " + len);
                }
                byte[] payload = readExact((int) len);
                if (mask != null) {
                    for (int i = 0; i < payload.length; i++) payload[i] ^= mask[i % 4];
                }

                if (opcode == 0x08) {
                    closeReason = "remote close";
                    break;
                } else if (opcode == 0x09) {
                    try { sendFrame(0x0A, payload); } catch (IOException ignored) {}
                } else if (opcode == 0x0A) {
                    // Pong
                } else if (opcode == 0x00) {
                    fragBuf.write(payload);
                    if (fin) {
                        byte[] all = fragBuf.toByteArray();
                        fragBuf.reset();
                        if (fragOpcode == 0x01 && listener != null) {
                            listener.onMessage(this, new String(all, StandardCharsets.UTF_8));
                        }
                        fragOpcode = -1;
                    }
                } else {
                    if (fin) {
                        if (opcode == 0x01 && listener != null) {
                            listener.onMessage(this, new String(payload, StandardCharsets.UTF_8));
                        }
                    } else {
                        fragOpcode = opcode;
                        fragBuf.reset();
                        fragBuf.write(payload);
                    }
                }
            }
        } catch (Exception ex) {
            closeReason = ex.getMessage() != null ? ex.getMessage() : ex.getClass().getSimpleName();
        } finally {
            close(closeReason);
        }
    }

    private void sendFrame(int opcode, byte[] payload) throws IOException {
        if (closed) throw new IOException("WebSocket is closed");
        byte[] mask = new byte[4];
        rng.nextBytes(mask);
        int len = payload.length;

        ByteArrayOutputStream frame = new ByteArrayOutputStream(len + 16);
        frame.write(0x80 | (opcode & 0x0F));
        if (len <= 125) {
            frame.write(0x80 | len);
        } else if (len <= 65535) {
            frame.write(0x80 | 126);
            frame.write((len >> 8) & 0xFF);
            frame.write(len & 0xFF);
        } else {
            frame.write(0x80 | 127);
            long l = len;
            for (int i = 7; i >= 0; i--) frame.write((int) ((l >> (i * 8)) & 0xFF));
        }
        frame.write(mask);
        byte[] masked = new byte[len];
        for (int i = 0; i < len; i++) masked[i] = (byte) (payload[i] ^ mask[i % 4]);
        frame.write(masked);

        synchronized (writeLock) {
            out.write(frame.toByteArray());
            out.flush();
        }
    }

    private int readByte() throws IOException {
        int v = in.read();
        if (v < 0) throw new EOFException("Unexpected EOF");
        return v;
    }

    private byte[] readExact(int n) throws IOException {
        byte[] buf = new byte[n];
        int off = 0;
        while (off < n) {
            int r = in.read(buf, off, n - off);
            if (r < 0) throw new EOFException("Unexpected EOF");
            off += r;
        }
        return buf;
    }

    private static String readAsciiLine(InputStream in) throws IOException {
        ByteArrayOutputStream baos = new ByteArrayOutputStream();
        while (true) {
            int c = in.read();
            if (c < 0) return baos.size() == 0 ? null : baos.toString("US-ASCII");
            if (c == '\n') break;
            if (c != '\r') baos.write(c);
        }
        return baos.toString("US-ASCII");
    }
}
