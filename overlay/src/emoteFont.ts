// The 5x7 pixel font the spell preset writes with: seven rows per letter,
// five bits per row, the high bit on the left. internal/emotes/plan.go lists
// the same characters, and a Go test checks that every one is here.

export const GLYPH_WIDTH = 5;
export const GLYPH_HEIGHT = 7;

const GLYPHS: Record<string, readonly number[]> = {
  "A": [14, 17, 17, 31, 17, 17, 17],
  "B": [30, 17, 17, 30, 17, 17, 30],
  "C": [14, 17, 16, 16, 16, 17, 14],
  "D": [30, 17, 17, 17, 17, 17, 30],
  "E": [31, 16, 16, 30, 16, 16, 31],
  "F": [31, 16, 16, 30, 16, 16, 16],
  "G": [14, 17, 16, 23, 17, 17, 14],
  "H": [17, 17, 17, 31, 17, 17, 17],
  "I": [14, 4, 4, 4, 4, 4, 14],
  "J": [7, 2, 2, 2, 2, 18, 12],
  "K": [17, 18, 20, 24, 20, 18, 17],
  "L": [16, 16, 16, 16, 16, 16, 31],
  "M": [17, 27, 21, 21, 17, 17, 17],
  "N": [17, 25, 21, 19, 17, 17, 17],
  "O": [14, 17, 17, 17, 17, 17, 14],
  "P": [30, 17, 17, 30, 16, 16, 16],
  "Q": [14, 17, 17, 17, 21, 18, 13],
  "R": [30, 17, 17, 30, 20, 18, 17],
  "S": [15, 16, 16, 14, 1, 1, 30],
  "T": [31, 4, 4, 4, 4, 4, 4],
  "U": [17, 17, 17, 17, 17, 17, 14],
  "V": [17, 17, 17, 17, 17, 10, 4],
  "W": [17, 17, 17, 21, 21, 27, 17],
  "X": [17, 17, 10, 4, 10, 17, 17],
  "Y": [17, 17, 10, 4, 4, 4, 4],
  "Z": [31, 1, 2, 4, 8, 16, 31],
  "0": [14, 17, 19, 21, 25, 17, 14],
  "1": [4, 12, 4, 4, 4, 4, 14],
  "2": [14, 17, 1, 6, 8, 16, 31],
  "3": [30, 1, 1, 14, 1, 1, 30],
  "4": [2, 6, 10, 18, 31, 2, 2],
  "5": [31, 16, 30, 1, 1, 17, 14],
  "6": [14, 16, 16, 30, 17, 17, 14],
  "7": [31, 1, 2, 4, 8, 8, 8],
  "8": [14, 17, 17, 14, 17, 17, 14],
  "9": [14, 17, 17, 15, 1, 1, 14],
  "!": [4, 4, 4, 4, 4, 0, 4],
  "?": [14, 17, 1, 6, 4, 0, 4],
  ".": [0, 0, 0, 0, 0, 0, 4],
  "'": [4, 4, 0, 0, 0, 0, 0],
  "+": [0, 4, 4, 31, 4, 4, 0],
  "-": [0, 0, 0, 31, 0, 0, 0],
  "#": [10, 10, 31, 10, 31, 10, 10],
  "&": [12, 18, 20, 8, 21, 18, 13],
  " ": [0, 0, 0, 0, 0, 0, 0],
};

export interface Cell {
  col: number;
  row: number;
  letter: number; // which character of the text it belongs to
}

/** layout is every lit cell of text, and how many columns wide it is. */
export function layout(text: string): { cells: Cell[]; cols: number } {
  const cells: Cell[] = [];
  const chars = [...text];
  chars.forEach((c, letter) => {
    (GLYPHS[c] ?? []).forEach((bits, row) => {
      for (let i = 0; i < GLYPH_WIDTH; i++) {
        if (bits & (1 << (GLYPH_WIDTH - 1 - i))) cells.push({ col: letter * (GLYPH_WIDTH + 1) + i, row, letter });
      }
    });
  });
  return { cells, cols: Math.max(0, chars.length * (GLYPH_WIDTH + 1) - 1) };
}
