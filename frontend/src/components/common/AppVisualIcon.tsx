import React from 'react';
import { FileCode, Gamepad, Globe, Headphones, Layers, Radio } from '../../icons';
import type { VisualAppInfo } from '../../types';

interface AppVisualIconProps {
  iconType: VisualAppInfo['iconType'];
  className?: string;
}

/**
 * Renders the appropriate monochrome category icon for a Windows application.
 */
export const AppVisualIcon: React.FC<AppVisualIconProps> = React.memo(
  ({ iconType, className = 'w-3.5 h-3.5 text-zinc-300' }) => {
    switch (iconType) {
      case 'chat':
        return <Headphones className={className} />;
      case 'game':
        return <Gamepad className={className} />;
      case 'browser':
        return <Globe className={className} />;
      case 'music':
        return <Radio className={className} />;
      case 'code':
        return <FileCode className={className} />;
      default:
        return <Layers className={className} />;
    }
  }
);

AppVisualIcon.displayName = 'AppVisualIcon';

