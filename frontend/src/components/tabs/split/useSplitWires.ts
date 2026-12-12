import type React from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';
import type { AppSplitTarget, WireEndpoint, WirePath } from '../../../types';
import type { DragWireHandle } from './DragWireOverlay';

function areWirePathsEqual(a: WirePath[], b: WirePath[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i].id !== b[i].id || a[i].target !== b[i].target || a[i].pathD !== b[i].pathD) {
      return false;
    }
  }
  return true;
}

interface UseSplitWiresOptions {
  configuredApps: string[];
  systemGateway: 'vpn' | 'direct';
  appRoutes: Record<string, AppSplitTarget>;
  showGhostLaneGateway: boolean;
  isActive: boolean;
}

/**
 * Computes and caches SVG Bezier wire geometry and coordinates ref-driven mouse drag state.
 */
export function useSplitWires({
  configuredApps,
  systemGateway,
  appRoutes,
  showGhostLaneGateway,
  isActive,
}: UseSplitWiresOptions) {
  const canvasRef = useRef<HTMLDivElement>(null);
  const appsScrollRef = useRef<HTMLDivElement>(null);
  const vpnDotRef = useRef<HTMLDivElement>(null);
  const directDotRef = useRef<HTMLDivElement>(null);
  const ghostLaneDotRef = useRef<HTMLDivElement>(null);
  const systemDotRef = useRef<HTMLDivElement>(null);
  const appDotRefs = useRef<Map<string, HTMLDivElement>>(new Map());
  const dragOverlayRef = useRef<DragWireHandle>(null);
  const isDraggingRef = useRef<boolean>(false);
  const canvasRectCacheRef = useRef<DOMRect | null>(null);
  const wireRafRef = useRef<number | null>(null);

  const [wirePaths, setWirePaths] = useState<WirePath[]>([]);
  const [selectedSourceId, setSelectedSourceId] = useState<string | null>(null);

  const updateWires = useCallback(() => {
    const canvasEl = canvasRef.current;
    const vpnDot = vpnDotRef.current;
    const directDot = directDotRef.current;
    if (!canvasEl || !vpnDot || !directDot) return;

    const canvasRect = canvasEl.getBoundingClientRect();
    if (canvasRect.width === 0 || canvasRect.height === 0) return;

    const vpnRect = vpnDot.getBoundingClientRect();
    const directRect = directDot.getBoundingClientRect();
    const ghostLaneDot = showGhostLaneGateway ? ghostLaneDotRef.current : null;
    const ghostLaneRect = ghostLaneDot ? ghostLaneDot.getBoundingClientRect() : null;
    const systemDot = systemDotRef.current;
    const sysRect = systemDot ? systemDot.getBoundingClientRect() : null;
    const scrollContainer = appsScrollRef.current;
    const scrollRect = scrollContainer ? scrollContainer.getBoundingClientRect() : null;

    const dotRects: Array<{ appPath: string; rect: DOMRect }> = [];
    if (scrollRect) {
      for (const appPath of configuredApps) {
        const dot = appDotRefs.current.get(appPath);
        if (dot) {
          dotRects.push({ appPath, rect: dot.getBoundingClientRect() });
        }
      }
    }

    const vpnCenter = {
      x: vpnRect.left + vpnRect.width / 2 - canvasRect.left,
      y: vpnRect.top + vpnRect.height / 2 - canvasRect.top,
    };

    const directCenter = {
      x: directRect.left + directRect.width / 2 - canvasRect.left,
      y: directRect.top + directRect.height / 2 - canvasRect.top,
    };

    const ghostLaneCenter =
      ghostLaneRect && ghostLaneRect.width > 0 && ghostLaneRect.height > 0
        ? {
            x: ghostLaneRect.left + ghostLaneRect.width / 2 - canvasRect.left,
            y: ghostLaneRect.top + ghostLaneRect.height / 2 - canvasRect.top,
          }
        : null;

    const endpoints: WireEndpoint[] = [];

    if (sysRect && sysRect.width > 0 && sysRect.height > 0) {
      endpoints.push({
        id: 'system',
        target: systemGateway,
        x1: sysRect.left + sysRect.width / 2 - canvasRect.left,
        y1: sysRect.top + sysRect.height / 2 - canvasRect.top,
      });
    }

    if (scrollRect) {
      for (const { appPath, rect: dotRect } of dotRects) {
        const isVisible =
          dotRect.bottom >= scrollRect.top - 4 && dotRect.top <= scrollRect.bottom + 4;
        if (isVisible && dotRect.width > 0 && dotRect.height > 0) {
          const raw = appRoutes[appPath] || (systemGateway === 'vpn' ? 'direct' : 'vpn');
          const target: AppSplitTarget =
            raw === 'ghost_lane' && (!showGhostLaneGateway || systemGateway !== 'vpn')
              ? 'direct'
              : raw;
          endpoints.push({
            id: appPath,
            target,
            x1: dotRect.left + dotRect.width / 2 - canvasRect.left,
            y1: dotRect.top + dotRect.height / 2 - canvasRect.top,
          });
        }
      }
    }

    const vpnEndpoints = endpoints.filter((e) => e.target === 'vpn');
    const directEndpoints = endpoints.filter((e) => e.target === 'direct');
    const ghostLaneEndpoints = endpoints.filter((e) => e.target === 'ghost_lane');

    const computePaths = (
      list: WireEndpoint[],
      centerPos: { x: number; y: number },
      target: AppSplitTarget
    ) => {
      const count = list.length;
      if (count === 0) return [];
      const maxSpread = Math.min(26, (count - 1) * 3.5);

      return list.map((ep, idx) => {
        const offsetY = count <= 1 ? 0 : -maxSpread / 2 + (idx / (count - 1)) * maxSpread;
        const targetX = centerPos.x;
        const targetY = centerPos.y + offsetY;
        const dx = Math.max(16, (targetX - ep.x1) * 0.52);
        const pathD = `M ${ep.x1} ${ep.y1} C ${ep.x1 + dx} ${ep.y1}, ${targetX - dx} ${targetY}, ${targetX} ${targetY}`;
        return {
          id: ep.id,
          target,
          pathD,
        };
      });
    };

    const newPaths = [
      ...computePaths(vpnEndpoints, vpnCenter, 'vpn'),
      ...computePaths(directEndpoints, directCenter, 'direct'),
      ...(ghostLaneCenter ? computePaths(ghostLaneEndpoints, ghostLaneCenter, 'ghost_lane') : []),
    ];

    setWirePaths((prev) => (areWirePathsEqual(prev, newPaths) ? prev : newPaths));
  }, [systemGateway, appRoutes, configuredApps, showGhostLaneGateway]);

  const isActiveRef = useRef(isActive);
  isActiveRef.current = isActive;

  const updateWiresRef = useRef(updateWires);
  updateWiresRef.current = updateWires;

  const lastMeasuredFnRef = useRef<(() => void) | null>(null);

  const scheduleWireUpdate = useCallback(() => {
    if (!isActiveRef.current) return;
    if (wireRafRef.current !== null) return;
    wireRafRef.current = requestAnimationFrame(() => {
      wireRafRef.current = null;
      if (isActiveRef.current) {
        updateWiresRef.current();
      }
    });
  }, []);

  useEffect(() => {
    if (isActive) {
      lastMeasuredFnRef.current = updateWires;
      scheduleWireUpdate();
    } else if (lastMeasuredFnRef.current !== updateWires) {
      lastMeasuredFnRef.current = updateWires;
      if (wireRafRef.current === null) {
        wireRafRef.current = requestAnimationFrame(() => {
          wireRafRef.current = null;
          updateWiresRef.current();
        });
      }
    }
  }, [updateWires, scheduleWireUpdate, isActive]);

  useEffect(() => {
    window.addEventListener('resize', scheduleWireUpdate);

    let ro: ResizeObserver | null = null;
    if (typeof ResizeObserver !== 'undefined' && canvasRef.current) {
      ro = new ResizeObserver(() => {
        scheduleWireUpdate();
      });
      ro.observe(canvasRef.current);
      if (appsScrollRef.current) {
        ro.observe(appsScrollRef.current);
      }
    }

    return () => {
      window.removeEventListener('resize', scheduleWireUpdate);
      if (ro) ro.disconnect();
      if (wireRafRef.current !== null) {
        cancelAnimationFrame(wireRafRef.current);
        wireRafRef.current = null;
      }
    };
  }, [scheduleWireUpdate]);

  const handleDragMouseMove = useCallback((e: MouseEvent) => {
    if (!isDraggingRef.current || !canvasRectCacheRef.current) return;
    const rect = canvasRectCacheRef.current;
    dragOverlayRef.current?.move(e.clientX - rect.left, e.clientY - rect.top);
  }, []);

  const handleCanvasMouseUp = useCallback(() => {
    if (isDraggingRef.current) {
      isDraggingRef.current = false;
      canvasRectCacheRef.current = null;
      dragOverlayRef.current?.stop();
      window.removeEventListener('mousemove', handleDragMouseMove);
    }
    setSelectedSourceId(null);
  }, [handleDragMouseMove]);

  const handleStartDrag = useCallback(
    (sourceId: string, e: React.MouseEvent) => {
      e.preventDefault();
      e.stopPropagation();
      if (!canvasRef.current) return;
      const canvasRect = canvasRef.current.getBoundingClientRect();
      canvasRectCacheRef.current = canvasRect;
      isDraggingRef.current = true;
      const startX = e.clientX - canvasRect.left;
      const startY = e.clientY - canvasRect.top;

      window.addEventListener('mousemove', handleDragMouseMove, { passive: true });
      setSelectedSourceId(sourceId);
      dragOverlayRef.current?.start(startX, startY);
    },
    [handleDragMouseMove]
  );

  useEffect(() => {
    window.addEventListener('mouseup', handleCanvasMouseUp);
    return () => {
      window.removeEventListener('mouseup', handleCanvasMouseUp);
      window.removeEventListener('mousemove', handleDragMouseMove);
    };
  }, [handleCanvasMouseUp, handleDragMouseMove]);

  return {
    canvasRef,
    appsScrollRef,
    vpnDotRef,
    directDotRef,
    ghostLaneDotRef,
    systemDotRef,
    appDotRefs,
    dragOverlayRef,
    wirePaths,
    selectedSourceId,
    setSelectedSourceId,
    scheduleWireUpdate,
    handleStartDrag,
    handleCanvasMouseUp,
  };
}

