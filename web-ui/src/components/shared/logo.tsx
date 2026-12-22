/** RuleFlow 标志（继承 currentColor） */
export function LogoMark(props: React.ComponentProps<"svg">) {
  return (
    <svg viewBox="0 0 20 20" fill="none" aria-hidden="true" {...props}>
      <circle cx="6" cy="5" r="2" fill="currentColor" />
      <path d="M6 7v3q0 2 2 3l4 2" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
      <path d="M6 10q0 2-1.5 3L3 14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" opacity="0.5" />
      <path d="M8 5h5q2 0 3 2l1.5 3" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="13" cy="16" r="1.6" fill="currentColor" />
      <circle cx="3" cy="15.5" r="1.3" fill="currentColor" opacity="0.5" />
      <circle cx="18" cy="11" r="1.6" fill="currentColor" />
    </svg>
  );
}
