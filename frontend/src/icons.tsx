import React from 'react';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { config, type IconDefinition } from '@fortawesome/fontawesome-svg-core';
import '@fortawesome/fontawesome-svg-core/styles.css';

import {
  faShuffle,
  faArrowUp,
  faArrowDown,
  faPlus,
  faTrashCan,
  faArrowsRotate,
  faFileCode,
  faGear,
  faMagnifyingGlass,
  faWifi,
  faServer,
  faGlobe,
  faXmark,
  faMinus,
  faBolt,
  faChevronRight,
  faCheck,
  faFolderOpen,
  faMicrochip,
  faLayerGroup,
  faCircleExclamation,
  faCircleInfo,
  faTriangleExclamation,
  faCircleQuestion,
  faTowerBroadcast,
  faGamepad,
  faWandMagicSparkles,
  faHeadphones,
  faDesktop,
  faSliders,
  faPenToSquare,
  faCopy,
  faBoxesPacking,
  faPuzzlePiece,
  faDownload,
  faTerminal,
  faPause,
  faPlay,
  faExpand,
  faLink,
  faFileImport,
  faArrowsUpDown,
  faCircleCheck,
  faClone,
  faWrench,
  faStar,
  faGripVertical,
  faEllipsisVertical,
  faChevronDown,
  faPlug,
} from '@fortawesome/free-solid-svg-icons';
import { faObjectUngroup, faStar as faStarRegular } from '@fortawesome/free-regular-svg-icons';

// Ensure FontAwesome doesn't dynamically inject <style> tags into head at runtime
config.autoAddCss = false;

export interface IconProps extends Omit<React.SVGAttributes<SVGSVGElement>, 'mask'> {
  className?: string;
  style?: React.CSSProperties;
  size?: number | string;
}

const EMPTY_STYLE: React.CSSProperties = {};

function createIcon(iconDef: IconDefinition, displayName: string) {
  const Component = React.memo(
    React.forwardRef<SVGSVGElement, IconProps>((props, ref) => {
      const { className, style, size, ...rest } = props;
      let customStyle: React.CSSProperties = style || EMPTY_STYLE;

      if (size !== undefined) {
        const dimension = typeof size === 'number' ? `${size}px` : size;
        customStyle = style
          ? { ...style, width: dimension, height: dimension }
          : { width: dimension, height: dimension };
      }

      return (
        <FontAwesomeIcon
          // @ts-ignore
          ref={ref}
          icon={iconDef}
          className={className}
          style={customStyle as any}
          {...rest}
        />
      );
    })
  );

  Component.displayName = displayName;
  return Component;
}

// 100% Offline Local FontAwesome Icons
export const Shuffle = createIcon(faShuffle, 'Shuffle');
export const ArrowUp = createIcon(faArrowUp, 'ArrowUp');
export const ArrowDown = createIcon(faArrowDown, 'ArrowDown');
export const Plus = createIcon(faPlus, 'Plus');
export const Trash2 = createIcon(faTrashCan, 'Trash2');
export const RefreshCw = createIcon(faArrowsRotate, 'RefreshCw');
export const FileCode = createIcon(faFileCode, 'FileCode');
export const Settings = createIcon(faGear, 'Settings');
export const Search = createIcon(faMagnifyingGlass, 'Search');
export const Wifi = createIcon(faWifi, 'Wifi');
export const Server = createIcon(faServer, 'Server');
export const Globe = createIcon(faGlobe, 'Globe');
export const X = createIcon(faXmark, 'X');
export const Minus = createIcon(faMinus, 'Minus');
export const Zap = createIcon(faBolt, 'Zap');
export const ChevronRight = createIcon(faChevronRight, 'ChevronRight');
export const Check = createIcon(faCheck, 'Check');
export const FolderOpen = createIcon(faFolderOpen, 'FolderOpen');
export const Cpu = createIcon(faMicrochip, 'Cpu');
export const Layers = createIcon(faLayerGroup, 'Layers');
export const AlertCircle = createIcon(faCircleExclamation, 'AlertCircle');
export const Info = createIcon(faCircleInfo, 'Info');
export const AlertTriangle = createIcon(faTriangleExclamation, 'AlertTriangle');
export const HelpCircle = createIcon(faCircleQuestion, 'HelpCircle');
export const Radio = createIcon(faTowerBroadcast, 'Radio');
export const Gamepad = createIcon(faGamepad, 'Gamepad');
export const Sparkles = createIcon(faWandMagicSparkles, 'Sparkles');
export const Headphones = createIcon(faHeadphones, 'Headphones');
export const Monitor = createIcon(faDesktop, 'Monitor');
export const Sliders = createIcon(faSliders, 'Sliders');
export const ObjectUngroup = createIcon(faObjectUngroup, 'ObjectUngroup');
export const Edit = createIcon(faPenToSquare, 'Edit');
export const Copy = createIcon(faCopy, 'Copy');
export const BoxesPacking = createIcon(faBoxesPacking, 'BoxesPacking');
export const PuzzlePiece = createIcon(faPuzzlePiece, 'PuzzlePiece');
export const Download = createIcon(faDownload, 'Download');
export const Terminal = createIcon(faTerminal, 'Terminal');
export const Pause = createIcon(faPause, 'Pause');
export const Play = createIcon(faPlay, 'Play');
export const Maximize2 = createIcon(faExpand, 'Maximize2');
export const LinkIcon = createIcon(faLink, 'LinkIcon');
export const FileImport = createIcon(faFileImport, 'FileImport');
export const ArrowUpDown = createIcon(faArrowsUpDown, 'ArrowUpDown');
export const CheckCircle = createIcon(faCircleCheck, 'CheckCircle');
export const Clone = createIcon(faClone, 'Clone');
export const Wrench = createIcon(faWrench, 'Wrench');
export const Star = createIcon(faStar, 'Star');
export const StarOutline = createIcon(faStarRegular, 'StarOutline');
export const GripVertical = createIcon(faGripVertical, 'GripVertical');
export const MoreVertical = createIcon(faEllipsisVertical, 'MoreVertical');
export const ChevronDown = createIcon(faChevronDown, 'ChevronDown');
export const Plug = createIcon(faPlug, 'Plug');

// Custom Brand Application Logo (Lightning Bolt + Star Wing Emblem)
export const AppLogo = React.forwardRef<SVGSVGElement, React.SVGProps<SVGSVGElement>>(
  ({ className = "w-4 h-4", fill = "currentColor", ...props }, ref) => (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 512 512"
      fill="none"
      className={className}
      {...props}
    >
      <path
        d="M324 12C337.5 19.2 342.1 36.2 333.8 49L264 156L476 205C493.4 209.1 499.8 230.6 487.1 243.3L380 350.4L308 302L376 234H220L324 12Z"
        fill={fill}
      />
      <path
        d="M188 500C174.5 492.8 169.9 475.8 178.2 463L248 356L36 307C18.6 302.9 12.2 281.4 24.9 268.7L132 161.6L204 210L136 278H292L188 500Z"
        fill={fill}
      />
    </svg>
  )
);
AppLogo.displayName = 'AppLogo';

// GitHub Brand Icon
export const Github = React.forwardRef<SVGSVGElement, React.SVGProps<SVGSVGElement>>(
  ({ className = "w-4 h-4", fill = "currentColor", ...props }, ref) => (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 24 24"
      fill={fill}
      className={className}
      {...props}
    >
      <path
        fillRule="evenodd"
        clipRule="evenodd"
        d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0112 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0022 12.017C22 6.484 17.522 2 12 2z"
      />
    </svg>
  )
);
Github.displayName = 'Github';

// Zeltun Engine Icon
export const ZeltunIcon = React.forwardRef<SVGSVGElement, React.SVGProps<SVGSVGElement>>(
  ({ className = "w-4 h-4", fill = "currentColor", ...props }, ref) => (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 160 160"
      fill="none"
      className={className}
      {...props}
    >
      <path
        d="M16 3H84L60 30H16ZM98 3H144L88 66H126L46 157L78 84H38ZM37 97H62L41 147H16ZM93 120H144V147H69Z"
        fill={fill}
      />
    </svg>
  )
);
ZeltunIcon.displayName = 'ZeltunIcon';

// Ghost Lane Kernel Split-Tunnel Plugin Icon
export const GhostLaneIcon = React.forwardRef<SVGSVGElement, React.SVGProps<SVGSVGElement>>(
  ({ className = 'w-4 h-4', fill = 'currentColor', ...props }, ref) => (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="3 2.5 19.75 19.75"
      fill="none"
      className={className}
      {...props}
    >
      <path
        fillRule="evenodd"
        clipRule="evenodd"
        d="M10.85 4.25H17.25L20.75 7.75V14.85L16.15 19.45L13.85 16.5L10.55 19.8L8.3 17.55L5 20.85V10.1L10.85 4.25ZM10.9 9.6L9.9 11.6H12.15L13.15 9.6H10.9ZM15.75 9.6L14.75 11.6H17L18 9.6H15.75Z"
        fill={fill}
      />
    </svg>
  )
);
GhostLaneIcon.displayName = 'GhostLaneIcon';

// Minimalist Square Expand & Compact Restore Icons for TitleBar
export const WindowExpandIcon = React.forwardRef<SVGSVGElement, React.SVGProps<SVGSVGElement>>(
  ({ className = 'w-3.5 h-3.5', ...props }, ref) => (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      {...props}
    >
      <rect x="3.5" y="3.5" width="9" height="9" rx="1.75" />
    </svg>
  )
);
WindowExpandIcon.displayName = 'WindowExpandIcon';

export const WindowCompactIcon = React.forwardRef<SVGSVGElement, React.SVGProps<SVGSVGElement>>(
  ({ className = 'w-3.5 h-3.5', ...props }, ref) => (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      {...props}
    >
      <rect x="2.75" y="5.25" width="8" height="8" rx="1.5" />
      <path d="M5.5 5.25V4A1.25 1.25 0 0 1 6.75 2.75H12A1.25 1.25 0 0 1 13.25 4v5.25A1.25 1.25 0 0 1 12 10.5h-1.25" />
    </svg>
  )
);
WindowCompactIcon.displayName = 'WindowCompactIcon';

export const TelegramIcon = React.forwardRef<SVGSVGElement, React.SVGProps<SVGSVGElement>>(
  ({ className = 'w-4 h-4', fill = 'currentColor', ...props }, ref) => (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 24 24"
      fill="none"
      className={className}
      {...props}
    >
      <path
        d="M21.93 3.47a1 1 0 0 0-1.08-.17L2.64 10.74a1.05 1.05 0 0 0 .08 1.98l4.53 1.44 1.73 5.56a.9.9 0 0 0 1.49.38l2.53-2.55 4.94 3.63a1.05 1.05 0 0 0 1.65-.63l2.63-16.05a1 1 0 0 0-.29-1.03ZM9.66 14.37l-.38 3.24-1.2-3.85 9.86-6.29-8.28 6.9Z"
        fill={fill}
      />
    </svg>
  )
);
TelegramIcon.displayName = 'TelegramIcon';

