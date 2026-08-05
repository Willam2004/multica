import { useCallback, useEffect, useState } from "react";
import { ArrowDown } from "lucide-react";
import { Button } from "@multica/ui/components/ui/button";
import { cn } from "@multica/ui/lib/utils";

const LATEST_VISIBILITY_THRESHOLD_PX = 160;

type ScrollToLatestButtonProps = {
  scrollContainerEl: HTMLElement | null;
  label: string;
  className?: string;
};

export function ScrollToLatestButton({
  scrollContainerEl,
  label,
  className,
}: ScrollToLatestButtonProps) {
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    const container = scrollContainerEl;
    if (!container) {
      setVisible(false);
      return;
    }

    const update = () => {
      const maxScrollTop = Math.max(0, container.scrollHeight - container.clientHeight);
      const distanceFromLatest = maxScrollTop - container.scrollTop;
      setVisible(
        maxScrollTop > 1 && distanceFromLatest > LATEST_VISIBILITY_THRESHOLD_PX,
      );
    };

    update();
    container.addEventListener("scroll", update, { passive: true });
    window.addEventListener("resize", update);

    const resizeObserver =
      typeof ResizeObserver === "undefined" ? null : new ResizeObserver(update);
    resizeObserver?.observe(container);
    if (container.firstElementChild) {
      resizeObserver?.observe(container.firstElementChild);
    }

    return () => {
      container.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
      resizeObserver?.disconnect();
    };
  }, [scrollContainerEl]);

  const scrollToLatest = useCallback(() => {
    const container = scrollContainerEl;
    if (!container) return;
    container.scrollTo({ top: container.scrollHeight, behavior: "smooth" });
  }, [scrollContainerEl]);

  if (!visible) return null;

  return (
    <Button
      type="button"
      size="sm"
      variant="secondary"
      onClick={scrollToLatest}
      aria-label={label}
      className={cn(
        "gap-1.5 rounded-full border bg-background/95 shadow-md backdrop-blur supports-[backdrop-filter]:bg-background/80",
        className,
      )}
    >
      <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
      {label}
    </Button>
  );
}
