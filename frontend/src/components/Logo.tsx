/** AI助手项目 Logo 组件 */

interface LogoProps {
  size?: number
  className?: string
  showText?: boolean
}

export function Logo({ size = 32, className = '', showText = true }: LogoProps) {
  return (
    <div className={`logo-container ${className}`} style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
      {/* SVG Logo */}
      <svg
        width={size}
        height={size}
        viewBox="0 0 48 48"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
      >
        {/* 外圈渐变圆环 */}
        <defs>
          <linearGradient id="logoGradient" x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" stopColor="#FFD700" />
            <stop offset="50%" stopColor="#FFA500" />
            <stop offset="100%" stopColor="#FF6B35" />
          </linearGradient>
        </defs>

        {/* 背景圆 */}
        <circle cx="24" cy="24" r="20" fill="url(#logoGradient)" opacity="0.1" />

        {/* 主图标 - AI 脑神经网络风格 */}
        <circle cx="24" cy="24" r="3" fill="url(#logoGradient)" />
        <circle cx="14" cy="16" r="2" fill="url(#logoGradient)" />
        <circle cx="34" cy="16" r="2" fill="url(#logoGradient)" />
        <circle cx="14" cy="32" r="2" fill="url(#logoGradient)" />
        <circle cx="34" cy="32" r="2" fill="url(#logoGradient)" />

        {/* 连接线 */}
        <line x1="24" y1="24" x2="14" y2="16" stroke="url(#logoGradient)" strokeWidth="1.5" opacity="0.6" />
        <line x1="24" y1="24" x2="34" y2="16" stroke="url(#logoGradient)" strokeWidth="1.5" opacity="0.6" />
        <line x1="24" y1="24" x2="14" y2="32" stroke="url(#logoGradient)" strokeWidth="1.5" opacity="0.6" />
        <line x1="24" y1="24" x2="34" y2="32" stroke="url(#logoGradient)" strokeWidth="1.5" opacity="0.6" />

        {/* 外圈 */}
        <circle
          cx="24"
          cy="24"
          r="18"
          stroke="url(#logoGradient)"
          strokeWidth="2"
          fill="none"
          opacity="0.8"
        />
      </svg>

      {/* Logo 文字 */}
      {showText && (
        <span style={{
          fontSize: size * 0.6,
          fontWeight: 600,
          background: 'linear-gradient(135deg, #FFD700 0%, #FFA500 50%, #FF6B35 100%)',
          WebkitBackgroundClip: 'text',
          WebkitTextFillColor: 'transparent',
          backgroundClip: 'text'
        }}>
          AI助手
        </span>
      )}
    </div>
  )
}

/** 简化版 Logo - 只有图标 */
export function LogoIcon({ size = 24, className = '' }: Omit<LogoProps, 'showText'>) {
  return <Logo size={size} className={className} showText={false} />
}
