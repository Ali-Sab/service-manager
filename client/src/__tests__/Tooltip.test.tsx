import { describe, it, expect } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { Tooltip } from "../components/Tooltip";

describe("Tooltip", () => {
  it("renders children", () => {
    render(<Tooltip text="hello"><span>target</span></Tooltip>);
    expect(screen.getByText("target")).toBeInTheDocument();
  });

  it("does not show tooltip text initially", () => {
    render(<Tooltip text="tooltip content"><span>target</span></Tooltip>);
    expect(screen.queryByText("tooltip content")).not.toBeInTheDocument();
  });

  it("shows tooltip text on mouseenter", () => {
    const { container } = render(<Tooltip text="tooltip content"><span>target</span></Tooltip>);
    fireEvent.mouseEnter(container.firstChild!);
    expect(screen.getByText("tooltip content")).toBeInTheDocument();
  });

  it("hides tooltip text on mouseleave", () => {
    const { container } = render(<Tooltip text="tooltip content"><span>target</span></Tooltip>);
    fireEvent.mouseEnter(container.firstChild!);
    expect(screen.getByText("tooltip content")).toBeInTheDocument();
    fireEvent.mouseLeave(container.firstChild!);
    expect(screen.queryByText("tooltip content")).not.toBeInTheDocument();
  });

  it("applies extra style to the wrapper", () => {
    const { container } = render(
      <Tooltip text="x" style={{ flexDirection: "column" }}><span>y</span></Tooltip>
    );
    const wrapper = container.firstChild as HTMLElement;
    expect(wrapper.style.flexDirection).toBe("column");
  });
});
