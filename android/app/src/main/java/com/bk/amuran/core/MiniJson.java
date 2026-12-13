package com.bk.amuran.core;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Minimal zero-dependency RFC 8259 JSON parser and serializer compatible with Android API 26+ and Java 11+.
 */
public final class MiniJson {

    private final String src;
    private int pos;

    private MiniJson(String src) {
        if (src != null && !src.isEmpty() && src.charAt(0) == '\uFEFF') {
            this.src = src.substring(1);
        } else {
            this.src = src != null ? src : "";
        }
    }

    public static Object parse(String json) {
        MiniJson p = new MiniJson(json);
        p.skipWs();
        if (p.pos >= p.src.length()) {
            throw new IllegalArgumentException("Empty JSON input");
        }
        Object v = p.readValue();
        p.skipWs();
        if (p.pos < p.src.length()) {
            throw new IllegalArgumentException("Trailing characters at offset " + p.pos);
        }
        return v;
    }

    @SuppressWarnings("unchecked")
    public static Map<String, Object> parseObject(String json) {
        Object v = parse(json);
        if (v instanceof Map) {
            return (Map<String, Object>) v;
        }
        throw new IllegalArgumentException("Expected JSON object");
    }

    public static String str(Map<String, Object> map, String key) {
        if (map == null) return "";
        Object v = map.get(key);
        return v == null ? "" : String.valueOf(v);
    }

    public static int numInt(Map<String, Object> map, String key, int def) {
        if (map == null) return def;
        Object v = map.get(key);
        if (v instanceof Number) return ((Number) v).intValue();
        if (v instanceof String) {
            try { return Integer.parseInt((String) v); } catch (NumberFormatException ignored) {}
        }
        return def;
    }

    public static long numLong(Map<String, Object> map, String key, long def) {
        if (map == null) return def;
        Object v = map.get(key);
        if (v instanceof Number) return ((Number) v).longValue();
        if (v instanceof String) {
            try { return Long.parseLong((String) v); } catch (NumberFormatException ignored) {}
        }
        return def;
    }

    public static boolean bool(Map<String, Object> map, String key, boolean def) {
        if (map == null) return def;
        Object v = map.get(key);
        if (v instanceof Boolean) return (Boolean) v;
        return def;
    }

    @SuppressWarnings("unchecked")
    public static Map<String, Object> obj(Map<String, Object> map, String key) {
        if (map == null) return null;
        Object v = map.get(key);
        return (v instanceof Map) ? (Map<String, Object>) v : null;
    }

    @SuppressWarnings("unchecked")
    public static List<Object> arr(Map<String, Object> map, String key) {
        if (map == null) return null;
        Object v = map.get(key);
        return (v instanceof List) ? (List<Object>) v : null;
    }

    public static String stringify(Object val) {
        StringBuilder sb = new StringBuilder();
        writeVal(sb, val, false, 0);
        return sb.toString();
    }

    public static String stringifyPretty(Object val) {
        StringBuilder sb = new StringBuilder();
        writeVal(sb, val, true, 0);
        return sb.toString();
    }

    private static void writeVal(StringBuilder sb, Object val, boolean pretty, int depth) {
        if (val == null) {
            sb.append("null");
        } else if (val instanceof Boolean || val instanceof Number) {
            sb.append(val.toString());
        } else if (val instanceof String) {
            writeStr(sb, (String) val);
        } else if (val instanceof Map<?, ?>) {
            Map<?, ?> m = (Map<?, ?>) val;
            sb.append('{');
            if (!m.isEmpty()) {
                boolean first = true;
                for (Map.Entry<?, ?> e : m.entrySet()) {
                    if (!first) sb.append(',');
                    if (pretty) {
                        sb.append('\n');
                        indent(sb, depth + 1);
                    }
                    writeStr(sb, String.valueOf(e.getKey()));
                    sb.append(pretty ? ": " : ":");
                    writeVal(sb, e.getValue(), pretty, depth + 1);
                    first = false;
                }
                if (pretty) {
                    sb.append('\n');
                    indent(sb, depth);
                }
            }
            sb.append('}');
        } else if (val instanceof List<?>) {
            List<?> l = (List<?>) val;
            sb.append('[');
            if (!l.isEmpty()) {
                for (int i = 0; i < l.size(); i++) {
                    if (i > 0) sb.append(',');
                    if (pretty) {
                        sb.append('\n');
                        indent(sb, depth + 1);
                    }
                    writeVal(sb, l.get(i), pretty, depth + 1);
                }
                if (pretty) {
                    sb.append('\n');
                    indent(sb, depth);
                }
            }
            sb.append(']');
        } else {
            writeStr(sb, val.toString());
        }
    }

    private static void indent(StringBuilder sb, int depth) {
        for (int i = 0; i < depth; i++) sb.append("  ");
    }

    private static void writeStr(StringBuilder sb, String s) {
        sb.append('"');
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            switch (c) {
                case '"': sb.append("\\\""); break;
                case '\\': sb.append("\\\\"); break;
                case '\b': sb.append("\\b"); break;
                case '\f': sb.append("\\f"); break;
                case '\n': sb.append("\\n"); break;
                case '\r': sb.append("\\r"); break;
                case '\t': sb.append("\\t"); break;
                default:
                    if (c < 0x20) {
                        sb.append(String.format("\\u%04x", (int) c));
                    } else {
                        sb.append(c);
                    }
            }
        }
        sb.append('"');
    }

    private void skipWs() {
        while (pos < src.length()) {
            char c = src.charAt(pos);
            if (c == ' ' || c == '\t' || c == '\r' || c == '\n') pos++;
            else break;
        }
    }

    private Object readValue() {
        skipWs();
        if (pos >= src.length()) throw new IllegalArgumentException("Unexpected end of JSON");
        char c = src.charAt(pos);
        switch (c) {
            case '{': return readObject();
            case '[': return readArray();
            case '"': return readString();
            case 't': expectLiteral("true"); return Boolean.TRUE;
            case 'f': expectLiteral("false"); return Boolean.FALSE;
            case 'n': expectLiteral("null"); return null;
            default:
                if (c == '-' || (c >= '0' && c <= '9')) return readNumber();
                throw new IllegalArgumentException("Unexpected char '" + c + "' at " + pos);
        }
    }

    private Map<String, Object> readObject() {
        pos++; // '{'
        Map<String, Object> map = new LinkedHashMap<>();
        skipWs();
        if (pos < src.length() && src.charAt(pos) == '}') {
            pos++;
            return map;
        }
        while (true) {
            skipWs();
            if (pos >= src.length() || src.charAt(pos) != '"') {
                throw new IllegalArgumentException("Expected object key string at " + pos);
            }
            String key = readString();
            skipWs();
            if (pos >= src.length() || src.charAt(pos) != ':') {
                throw new IllegalArgumentException("Expected ':' at " + pos);
            }
            pos++;
            Object val = readValue();
            map.put(key, val);
            skipWs();
            if (pos >= src.length()) throw new IllegalArgumentException("Unterminated object");
            char next = src.charAt(pos++);
            if (next == '}') break;
            if (next != ',') throw new IllegalArgumentException("Expected ',' or '}' at " + (pos - 1));
        }
        return map;
    }

    private List<Object> readArray() {
        pos++; // '['
        List<Object> list = new ArrayList<>();
        skipWs();
        if (pos < src.length() && src.charAt(pos) == ']') {
            pos++;
            return list;
        }
        while (true) {
            list.add(readValue());
            skipWs();
            if (pos >= src.length()) throw new IllegalArgumentException("Unterminated array");
            char next = src.charAt(pos++);
            if (next == ']') break;
            if (next != ',') throw new IllegalArgumentException("Expected ',' or ']' at " + (pos - 1));
        }
        return list;
    }

    private String readString() {
        pos++; // opening '"'
        int start = pos;
        int len = src.length();
        while (pos < len) {
            char c = src.charAt(pos);
            if (c == '"') {
                String fast = src.substring(start, pos);
                pos++;
                return fast;
            }
            if (c == '\\') {
                break;
            }
            pos++;
        }
        StringBuilder sb = new StringBuilder(Math.max(16, (pos - start) + 32));
        if (pos > start) {
            sb.append(src, start, pos);
        }
        while (pos < len) {
            char c = src.charAt(pos++);
            if (c == '"') return sb.toString();
            if (c == '\\') {
                if (pos >= len) throw new IllegalArgumentException("Unterminated escape");
                char e = src.charAt(pos++);
                switch (e) {
                    case '"': sb.append('"'); break;
                    case '\\': sb.append('\\'); break;
                    case '/': sb.append('/'); break;
                    case 'b': sb.append('\b'); break;
                    case 'f': sb.append('\f'); break;
                    case 'n': sb.append('\n'); break;
                    case 'r': sb.append('\r'); break;
                    case 't': sb.append('\t'); break;
                    case 'u':
                        if (pos + 4 > len) throw new IllegalArgumentException("Invalid \\u escape");
                        sb.append((char) Integer.parseInt(src.substring(pos, pos + 4), 16));
                        pos += 4;
                        break;
                    default:
                        throw new IllegalArgumentException("Invalid escape \\" + e);
                }
            } else {
                sb.append(c);
            }
        }
        throw new IllegalArgumentException("Unterminated string");
    }

    private void expectLiteral(String lit) {
        if (!src.startsWith(lit, pos)) {
            throw new IllegalArgumentException("Expected " + lit + " at " + pos);
        }
        pos += lit.length();
    }

    private Number readNumber() {
        int start = pos;
        if (src.charAt(pos) == '-') pos++;
        boolean isFloat = false;
        while (pos < src.length()) {
            char c = src.charAt(pos);
            if (c >= '0' && c <= '9') {
                pos++;
            } else if (c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
                if (c == '-' && pos == start) break;
                isFloat = true;
                pos++;
            } else {
                break;
            }
        }
        String numStr = src.substring(start, pos);
        if (isFloat) return Double.parseDouble(numStr);
        long v = Long.parseLong(numStr);
        if (v >= Integer.MIN_VALUE && v <= Integer.MAX_VALUE) return (int) v;
        return v;
    }
}
