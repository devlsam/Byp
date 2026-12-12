import React from 'react';
import { motion, type Variants } from 'framer-motion';

export interface TextAnimateProps {
  children: string;
  delay?: number;
  duration?: number;
  className?: string;
}

/**
 * Character-by-character slide-left spring text reveal used in LoadingOverlay.
 */
export const TextAnimate: React.FC<TextAnimateProps> = ({
  children,
  delay = 0,
  duration = 0.36,
  className = '',
}) => {
  const containerVariants: Variants = {
    hidden: { opacity: 0 },
    show: {
      opacity: 1,
      transition: {
        staggerChildren: 0.026,
        delayChildren: delay,
      },
    },
  };

  const itemVariants: Variants = {
    hidden: { opacity: 0, x: 22, filter: 'blur(5px)' },
    show: {
      opacity: 1,
      x: 0,
      filter: 'blur(0px)',
      transition: {
        type: 'spring',
        damping: 18,
        stiffness: 240,
        duration,
      },
    },
  };

  const words = children.split(' ');
  return (
    <span className={className}>
      <motion.span
        variants={containerVariants}
        initial="hidden"
        animate="show"
        className="inline-flex flex-wrap items-center justify-center"
      >
        {words.map((word, wordIndex) => (
          <span key={wordIndex} className="inline-block whitespace-nowrap mr-[0.25em]">
            {word.split('').map((char, charIndex) => (
              <motion.span
                key={`${wordIndex}-${charIndex}`}
                variants={itemVariants}
                className="inline-block"
              >
                {char}
              </motion.span>
            ))}
          </span>
        ))}
      </motion.span>
    </span>
  );
};

