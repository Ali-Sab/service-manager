import { useState } from "react";

interface Props {
  text: string;
  children: React.ReactNode;
  style?: React.CSSProperties;
}

export function Tooltip({ text, children, style }: Props) {
  const [show, setShow] = useState(false);

  return (
    <div
      style={{ position: "relative", display: "flex", ...style }}
      onMouseEnter={() => setShow(true)}
      onMouseLeave={() => setShow(false)}
    >
      {children}
      {show && (
        <div style={box}>
          {text}
          <div style={arrowOuter} />
          <div style={arrowInner} />
        </div>
      )}
    </div>
  );
}

const box: React.CSSProperties = {
  position: "absolute",
  bottom: "calc(100% + 8px)",
  left: "50%",
  transform: "translateX(-50%)",
  background: "#0f172a",
  border: "1px solid #334155",
  color: "#e2e8f0",
  fontSize: "0.75rem",
  lineHeight: "1.5",
  padding: "6px 10px",
  borderRadius: 6,
  width: 320,
  whiteSpace: "normal",
  textAlign: "left",
  zIndex: 100,
  pointerEvents: "none",
  boxShadow: "0 4px 12px rgba(0,0,0,0.5)",
};

const arrowOuter: React.CSSProperties = {
  position: "absolute",
  top: "100%",
  left: "50%",
  transform: "translateX(-50%)",
  width: 0,
  height: 0,
  borderLeft: "6px solid transparent",
  borderRight: "6px solid transparent",
  borderTop: "6px solid #334155",
};

const arrowInner: React.CSSProperties = {
  position: "absolute",
  top: "calc(100% - 1px)",
  left: "50%",
  transform: "translateX(-50%)",
  width: 0,
  height: 0,
  borderLeft: "5px solid transparent",
  borderRight: "5px solid transparent",
  borderTop: "5px solid #0f172a",
};
