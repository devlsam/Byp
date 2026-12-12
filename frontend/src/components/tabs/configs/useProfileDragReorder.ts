import type React from 'react';
import { useCallback, useMemo, useRef, useState } from 'react';

export interface ProfileDragHandlers {
  onDragStart: (id: string, e: React.DragEvent) => void;
  onDragOver: (id: string, e: React.DragEvent) => void;
  onDragLeave: (id: string) => void;
  onDrop: (targetId: string, e: React.DragEvent) => void;
  onDragEnd: () => void;
}

/**
 * Ref-stabilized drag-and-drop reorder state so dragover movements
 * do not recreate handler references across ProfileRow items.
 */
export function useProfileDragReorder(
  onReorderProfile: (draggedId: string, targetId: string, position: 'above' | 'below') => void
) {
  const [draggedId, setDraggedId] = useState<string | null>(null);
  const [dropTarget, setDropTarget] = useState<{ id: string; position: 'above' | 'below' } | null>(
    null
  );

  const draggedIdRef = useRef<string | null>(null);
  const dropTargetRef = useRef<{ id: string; position: 'above' | 'below' } | null>(null);
  const onReorderRef = useRef(onReorderProfile);
  onReorderRef.current = onReorderProfile;

  const onDragStart = useCallback((id: string, e: React.DragEvent) => {
    draggedIdRef.current = id;
    setDraggedId(id);
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', id);
  }, []);

  const onDragOver = useCallback((id: string, e: React.DragEvent) => {
    e.preventDefault();
    const currentDragged = draggedIdRef.current;
    if (!currentDragged || currentDragged === id) {
      if (dropTargetRef.current) {
        dropTargetRef.current = null;
        setDropTarget(null);
      }
      return;
    }
    e.dataTransfer.dropEffect = 'move';
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const position: 'above' | 'below' = e.clientY < rect.top + rect.height / 2 ? 'above' : 'below';
    if (dropTargetRef.current?.id !== id || dropTargetRef.current?.position !== position) {
      const next = { id, position };
      dropTargetRef.current = next;
      setDropTarget(next);
    }
  }, []);

  const onDragLeave = useCallback((id: string) => {
    if (dropTargetRef.current?.id === id) {
      dropTargetRef.current = null;
      setDropTarget(null);
    }
  }, []);

  const onDrop = useCallback((targetId: string, e: React.DragEvent) => {
    e.preventDefault();
    const sourceId = draggedIdRef.current || e.dataTransfer.getData('text/plain');
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const position: 'above' | 'below' = e.clientY < rect.top + rect.height / 2 ? 'above' : 'below';
    draggedIdRef.current = null;
    dropTargetRef.current = null;
    setDraggedId(null);
    setDropTarget(null);
    if (sourceId && targetId && sourceId !== targetId) {
      onReorderRef.current(sourceId, targetId, position);
    }
  }, []);

  const onDragEnd = useCallback(() => {
    draggedIdRef.current = null;
    dropTargetRef.current = null;
    setDraggedId(null);
    setDropTarget(null);
  }, []);

  const dragHandlers = useMemo<ProfileDragHandlers>(
    () => ({ onDragStart, onDragOver, onDragLeave, onDrop, onDragEnd }),
    [onDragStart, onDragOver, onDragLeave, onDrop, onDragEnd]
  );

  return {
    draggedId,
    dropTarget,
    dragHandlers,
  };
}

