"use client";

import { useState, type ChangeEvent, type Ref } from "react";

type FilePickerProps = {
  accept?: string;
  multiple?: boolean;
  disabled?: boolean;
  ariaLabel?: string;
  buttonLabel?: string;
  /** Overrides the internally tracked selection label (e.g. parent clears the file). */
  selectedLabel?: string;
  inputRef?: Ref<HTMLInputElement>;
  onChange: (event: ChangeEvent<HTMLInputElement>) => void;
};

/** Shared file chooser: heritage-styled button + selected file name, native input hidden. */
export function FilePicker({ accept, multiple, disabled, ariaLabel, buttonLabel = "Chọn tệp", selectedLabel, inputRef, onChange }: FilePickerProps) {
  const [names, setNames] = useState("");
  const label = selectedLabel ?? names;
  return (
    <span className={`file-picker${disabled ? " is-disabled" : ""}`}>
      <span className="file-picker-button" aria-hidden="true">{buttonLabel}</span>
      <span className="file-picker-name">{label || "Chưa chọn tệp nào"}</span>
      <input
        ref={inputRef}
        className="file-picker-input"
        type="file"
        accept={accept}
        multiple={multiple}
        disabled={disabled}
        aria-label={ariaLabel ?? buttonLabel}
        onChange={(event) => {
          const files = Array.from(event.target.files ?? []);
          setNames(files.length > 1 ? `${files.length} tệp: ${files.map((file) => file.name).join(", ")}` : files[0]?.name ?? "");
          onChange(event);
        }}
      />
    </span>
  );
}
