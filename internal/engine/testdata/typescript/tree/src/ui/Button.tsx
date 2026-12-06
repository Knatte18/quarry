import React from "react";

export interface ButtonProps {
  label: string;
  onClick?: () => void;
}

/** A clickable button. */
export const Button = ({ label, onClick }: ButtonProps) => (
  <button onClick={onClick}>{label}</button>
);

export default function App() {
  const inner = () => <Button label="x" />;
  return <div>{inner()}</div>;
}
