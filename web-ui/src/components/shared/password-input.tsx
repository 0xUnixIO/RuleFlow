import { useState, type ComponentProps } from "react";
import { Eye, EyeOff } from "lucide-react";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group";

type PasswordInputProps = Omit<ComponentProps<"input">, "type"> & {
  /** 受控的明文显示状态；不传时由组件自己管理。 */
  visible?: boolean;
  onVisibleChange?: (visible: boolean) => void;
};

/** 带“显示 / 隐藏”切换的密码框。 */
export function PasswordInput({ visible: visibleProp, onVisibleChange, ...props }: PasswordInputProps) {
  const [visibleState, setVisibleState] = useState(false);
  const visible = visibleProp ?? visibleState;
  const setVisible = (next: boolean) => {
    setVisibleState(next);
    onVisibleChange?.(next);
  };
  return (
    <InputGroup>
      <InputGroupInput {...props} type={visible ? "text" : "password"} />
      <InputGroupAddon align="inline-end">
        <InputGroupButton
          size="icon-xs"
          tabIndex={-1}
          aria-label={visible ? "隐藏密码" : "显示密码"}
          onClick={() => setVisible(!visible)}
        >
          {visible ? <EyeOff /> : <Eye />}
        </InputGroupButton>
      </InputGroupAddon>
    </InputGroup>
  );
}
