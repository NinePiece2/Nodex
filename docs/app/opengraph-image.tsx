import { ImageResponse } from "next/og";
import { nodexMarkDataUrl } from "@/lib/nodex-logo";

export const alt = "Nodex documentation";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

export default function OpenGraphImage() {
  return new ImageResponse(
    (
      <div
        style={{
          display: "flex",
          flexDirection: "column",
          justifyContent: "center",
          width: "100%",
          height: "100%",
          padding: "80px 96px",
          background: "#111915",
          color: "#f4f4f5",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 30 }}>
          <img src={nodexMarkDataUrl} width={132} height={132} alt="" />
          <div style={{ display: "flex", flexDirection: "column" }}>
            <div style={{ fontSize: 88, fontWeight: 700 }}>Nodex</div>
            <div style={{ color: "#86efac", fontSize: 25, letterSpacing: 4 }}>DOCUMENTATION</div>
          </div>
        </div>
        <div style={{ marginTop: 55, fontSize: 38, lineHeight: 1.35, color: "#d4ded7" }}>
          Read-only Dell switch visibility in UniFi Network.
        </div>
      </div>
    ),
    size,
  );
}
