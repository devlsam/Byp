import React, { useCallback, useEffect, useImperativeHandle, useRef, forwardRef } from 'react';

export interface DragWireHandle {
  start: (startX: number, startY: number) => void;
  move: (x: number, y: number) => void;
  stop: () => void;
}

/**
 * Ref-driven SVG drag preview overlay so 120Hz mouse movement never triggers
 * React reconciliation across the application list or canvas.
 */
export const DragWireOverlay = React.memo(
  forwardRef<DragWireHandle>((_, ref) => {
    const groupRef = useRef<SVGGElement>(null);
    const glowRef = useRef<SVGPathElement>(null);
    const dashRef = useRef<SVGPathElement>(null);
    const startRef = useRef<{ x: number; y: number }>({ x: 0, y: 0 });
    const latestRef = useRef<{ x: number; y: number }>({ x: 0, y: 0 });
    const rafRef = useRef<number | null>(null);

    const flush = useCallback(() => {
      rafRef.current = null;
      const sx = startRef.current.x;
      const sy = startRef.current.y;
      const cx = latestRef.current.x;
      const cy = latestRef.current.y;
      const dx = Math.max(20, (cx - sx) * 0.5);
      const d = `M ${sx} ${sy} C ${sx + dx} ${sy}, ${cx - dx} ${cy}, ${cx} ${cy}`;
      glowRef.current?.setAttribute('d', d);
      dashRef.current?.setAttribute('d', d);
    }, []);

    useImperativeHandle(
      ref,
      () => ({
        start(x: number, y: number) {
          startRef.current = { x, y };
          latestRef.current = { x, y };
          if (groupRef.current) groupRef.current.style.display = 'inline';
          flush();
        },
        move(x: number, y: number) {
          latestRef.current = { x, y };
          if (rafRef.current === null) {
            rafRef.current = requestAnimationFrame(flush);
          }
        },
        stop() {
          if (rafRef.current !== null) {
            cancelAnimationFrame(rafRef.current);
            rafRef.current = null;
          }
          if (groupRef.current) groupRef.current.style.display = 'none';
        },
      }),
      [flush]
    );

    useEffect(() => {
      return () => {
        if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
      };
    }, []);

    return (
      <g ref={groupRef} style={{ display: 'none' }}>
        <path
          ref={glowRef}
          d=""
          fill="none"
          stroke="rgba(255, 255, 255, 0.25)"
          strokeWidth={4}
          strokeLinecap="round"
        />
        <path
          ref={dashRef}
          d=""
          fill="none"
          stroke="#ffffff"
          strokeWidth={2}
          strokeDasharray="3 3"
          strokeLinecap="round"
        />
      </g>
    );
  })
);

DragWireOverlay.displayName = 'DragWireOverlay';

