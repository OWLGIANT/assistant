/** Wise 项目 Logo 组件 */

interface LogoProps {
  size?: number
  className?: string
  showText?: boolean
}

export function Logo({ size = 32, className = '', showText = true }: LogoProps) {
  return (
    <div className={`logo-container ${className}`} style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
      {/* 猫头鹰图标 */}
      <svg
        width={size}
        height={size}
        viewBox="0 0 100 100"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
      >
        <defs>
          {/* 瞳孔渐变 */}
          <radialGradient id="pupilGradient" cx="30%" cy="30%">
            <stop offset="0%" stopColor="#4a4a4a" stopOpacity="1" />
            <stop offset="70%" stopColor="#2a2a2a" stopOpacity="1" />
            <stop offset="100%" stopColor="#0a0a0a" stopOpacity="1" />
          </radialGradient>
        </defs>

        {/* 背景 */}
        <circle cx="50" cy="50" r="48" fill="#ffffff" />

        {/* 猫头鹰 (1.4倍放大) */}
        <g transform="translate(50, 50) scale(1.4) translate(-50, -50)">
          {/* 轮廓 */}
          <path d="M 50 20 C 35 20, 25 30, 25 45 L 25 60 C 25 75, 35 85, 50 85 C 65 85, 75 75, 75 60 L 75 45 C 75 30, 65 20, 50 20 Z"
                fill="none" stroke="#1a1a1a" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"/>

          {/* 耳朵 - 左 */}
          <path d="M 30 23 Q 25 15, 28 10" fill="none" stroke="#1a1a1a" strokeWidth="2.5" strokeLinecap="round"/>
          <path d="M 32 24 Q 28 17, 30 12" fill="none" stroke="#1a1a1a" strokeWidth="2" strokeLinecap="round"/>

          {/* 耳朵 - 右 */}
          <path d="M 70 23 Q 75 15, 72 10" fill="none" stroke="#1a1a1a" strokeWidth="2.5" strokeLinecap="round"/>
          <path d="M 68 24 Q 72 17, 70 12" fill="none" stroke="#1a1a1a" strokeWidth="2" strokeLinecap="round"/>

          {/* 面盘 */}
          <path d="M 32 35 Q 28 45, 32 55" fill="none" stroke="#1a1a1a" strokeWidth="1.5" strokeLinecap="round"/>
          <path d="M 68 35 Q 72 45, 68 55" fill="none" stroke="#1a1a1a" strokeWidth="1.5" strokeLinecap="round"/>

          {/* 左眼 */}
          <circle cx="40" cy="42" r="10" fill="none" stroke="#1a1a1a" strokeWidth="2.5"/>
          <circle cx="40" cy="42" r="8" fill="none" stroke="#1a1a1a" strokeWidth="1"/>
          <circle cx="40" cy="42" r="4" fill="url(#pupilGradient)"/>
          <circle cx="41.5" cy="40.5" r="1.5" fill="#ffffff"/>
          <circle cx="38.5" cy="43.5" r="0.6" fill="#ffffff" opacity="0.5"/>

          {/* 右眼 */}
          <circle cx="60" cy="42" r="10" fill="none" stroke="#1a1a1a" strokeWidth="2.5"/>
          <circle cx="60" cy="42" r="8" fill="none" stroke="#1a1a1a" strokeWidth="1"/>
          <circle cx="60" cy="42" r="4" fill="url(#pupilGradient)"/>
          <circle cx="61.5" cy="40.5" r="1.5" fill="#ffffff"/>
          <circle cx="58.5" cy="43.5" r="0.6" fill="#ffffff" opacity="0.5"/>

          {/* 喙 */}
          <path d="M 50 48 Q 48 50, 47 53 Q 48 55, 50 56 Q 52 55, 53 53 Q 52 50, 50 48 Z"
                fill="#1a1a1a" stroke="#1a1a1a" strokeWidth="1" strokeLinejoin="round"/>

          {/* 胸部羽毛 */}
          <path d="M 45 62 Q 50 60, 55 62" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>
          <path d="M 43 67 Q 50 65, 57 67" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>
          <path d="M 42 72 Q 50 70, 58 72" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>
          <path d="M 44 77 Q 50 75, 56 77" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>

          {/* 翅膀 - 左 */}
          <path d="M 30 55 Q 28 60, 28 65 Q 28 70, 30 75" fill="none" stroke="#1a1a1a" strokeWidth="1.5" strokeLinecap="round"/>
          <path d="M 32 58 L 26 62" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>
          <path d="M 32 65 L 26 68" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>
          <path d="M 32 72 L 26 74" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>

          {/* 翅膀 - 右 */}
          <path d="M 70 55 Q 72 60, 72 65 Q 72 70, 70 75" fill="none" stroke="#1a1a1a" strokeWidth="1.5" strokeLinecap="round"/>
          <path d="M 68 58 L 74 62" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>
          <path d="M 68 65 L 74 68" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>
          <path d="M 68 72 L 74 74" fill="none" stroke="#1a1a1a" strokeWidth="1" strokeLinecap="round"/>

          {/* 爪子 */}
          <path d="M 42 85 L 40 88 M 45 85 L 45 89 M 48 85 L 48 88" stroke="#1a1a1a" strokeWidth="1.5" strokeLinecap="round"/>
          <path d="M 52 85 L 52 88 M 55 85 L 55 89 M 58 85 L 60 88" stroke="#1a1a1a" strokeWidth="1.5" strokeLinecap="round"/>
        </g>
      </svg>

      {/* Wise 艺术字 */}
      {showText && (
        <svg
          width={size * 2.5}
          height={size * 0.8}
          viewBox="0 0 120 40"
          xmlns="http://www.w3.org/2000/svg"
        >
          <defs>
            {/* 渐变色 */}
            <linearGradient id="textGradient" x1="0%" y1="0%" x2="100%" y2="0%">
              <stop offset="0%" stopColor="#2c3e50" />
              <stop offset="50%" stopColor="#34495e" />
              <stop offset="100%" stopColor="#2c3e50" />
            </linearGradient>

            {/* 阴影 */}
            <filter id="shadow">
              <feDropShadow dx="0" dy="2" stdDeviation="2" floodOpacity="0.2"/>
            </filter>
          </defs>

          <text
            x="60"
            y="28"
            fontFamily="'Georgia', 'Times New Roman', serif"
            fontSize="32"
            fontWeight="600"
            fontStyle="italic"
            textAnchor="middle"
            fill="url(#textGradient)"
            filter="url(#shadow)"
            letterSpacing="2"
          >
            Wise
          </text>

          {/* 下划线装饰 */}
          <path
            d="M 20 34 Q 60 36, 100 34"
            stroke="url(#textGradient)"
            strokeWidth="1.5"
            fill="none"
            opacity="0.6"
          />
        </svg>
      )}
    </div>
  )
}

/** 简化版 Logo - 只有图标 */
export function LogoIcon({ size = 24, className = '' }: Omit<LogoProps, 'showText'>) {
  return <Logo size={size} className={className} showText={false} />
}
