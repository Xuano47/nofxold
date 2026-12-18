import React from 'react'

interface DeepVoidBackgroundProps extends React.HTMLAttributes<HTMLDivElement> {
  children?: React.ReactNode
  className?: string
  disableAnimation?: boolean
}

export function DeepVoidBackground({
  children,
  className = '',
  disableAnimation: _disableAnimation = false,
  ...props
}: DeepVoidBackgroundProps) {
  return (
    <div
      className={`relative w-full min-h-screen bg-[#F7F7F5] text-[#111111] flex flex-col ${className}`}
      {...props}
    >
      <div className="relative z-10 flex-1 flex flex-col h-full w-full">
        {children}
      </div>
    </div>
  )
}
