# Handoff

## State
IPTV server running at http://127.0.0.1:3002 with 161 channels and 5 addins (samsung-tv-sdb, samsung-multiscreen, dlna-cast, free-streaming, us-channels). Samsung TV (UA65JU7500, 192.168.0.132) verified: Multiscreen/DIAL API on port 8001 working, SDB port 26101 open but authorization expired (7-day limit). Three .wgt files downloaded to C:\Users\Jerom\TV-IPTV\samsung-apps\ (VortixTV, VexonTV, Kodi-Samsung.tpk). dlnapass built successfully.

## Next
1. Re-authorize Developer Mode on TV (Settings → General → Developer Mode → OFF→ON → accept prompt)
2. Connect SDB: "C:\tizen-studio\tools\sdb.exe" connect 192.168.0.132:26101
3. Install .wgt apps via IPTV UI /api/addins/samsung-tv/install
4. Test app launch and DIAL casting via Samsung Multiscreen addin
5. Configure MCP bridges for claude-code-router, colab-mcp, spec-kit

## Context
SDB auth expires every 7 days — must re-enable on TV each time. TV uses Samsung Multiscreen (port 8001) not standard UPnP DLNA. DIAL launch returns 404 on this model — use SDB for app install/launch. Kodi file is .tpk not .wgt (WASM build). Go installed at C:\Program Files\Go\bin\go.exe.
