import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ScrollToLatestButton } from "./scroll-to-latest-button";

function scrollContainer({
  scrollTop,
  scrollHeight = 1200,
  clientHeight = 400,
}: {
  scrollTop: number;
  scrollHeight?: number;
  clientHeight?: number;
}) {
  const el = document.createElement("div");
  Object.defineProperties(el, {
    scrollTop: { configurable: true, writable: true, value: scrollTop },
    scrollHeight: { configurable: true, value: scrollHeight },
    clientHeight: { configurable: true, value: clientHeight },
    scrollTo: { configurable: true, value: vi.fn() },
  });
  return el;
}

describe("ScrollToLatestButton", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows when the reader is far from the latest activity", () => {
    const container = scrollContainer({ scrollTop: 100 });

    render(
      <ScrollToLatestButton
        scrollContainerEl={container}
        label="View latest activity"
      />,
    );

    expect(
      screen.getByRole("button", { name: "View latest activity" }),
    ).toBeTruthy();
  });

  it("stays hidden when the reader is already near the latest activity", () => {
    const container = scrollContainer({ scrollTop: 700 });

    render(
      <ScrollToLatestButton
        scrollContainerEl={container}
        label="View latest activity"
      />,
    );

    expect(
      screen.queryByRole("button", { name: "View latest activity" }),
    ).toBeNull();
  });

  it("scrolls to the end of the issue timeline", () => {
    const container = scrollContainer({ scrollTop: 0 });

    render(
      <ScrollToLatestButton
        scrollContainerEl={container}
        label="View latest activity"
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "View latest activity" }));

    expect(container.scrollTo).toHaveBeenCalledWith({
      top: 1200,
      behavior: "smooth",
    });
  });

  it("hides after the reader scrolls near the end", () => {
    const container = scrollContainer({ scrollTop: 0 });

    render(
      <ScrollToLatestButton
        scrollContainerEl={container}
        label="View latest activity"
      />,
    );

    container.scrollTop = 700;
    fireEvent.scroll(container);

    expect(
      screen.queryByRole("button", { name: "View latest activity" }),
    ).toBeNull();
  });
});
