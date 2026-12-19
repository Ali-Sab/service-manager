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
      className="tooltip-wrap"
      style={style}
      onMouseEnter={() => setShow(true)}
      onMouseLeave={() => setShow(false)}
    >
      {children}
      {show && (
        <div className="tooltip">
          {text}
          <div className="tooltip-arrow-outer" />
          <div className="tooltip-arrow-inner" />
        </div>
      )}
    </div>
  );
}
