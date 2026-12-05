import { describe, expect, it } from "vitest";
import {
  arrangeOver,
  moveTodoTo,
  sameTodoOrder,
  sortByTodoOrder,
  startArrangement,
} from "@/workspace/notebook-drag";

describe("arrangeOver", () => {
  it("moves the dragged todo onto the row the pointer entered", () => {
    const start = startArrangement([1, 2, 3], 1);
    expect(arrangeOver(start, 3).order).toEqual([2, 3, 1]);
  });

  it("changes nothing when the same row is entered twice running", () => {
    const start = startArrangement([1, 2, 3], 1);
    const once = arrangeOver(start, 3);
    expect(arrangeOver(once, 3).order).toEqual([2, 3, 1]);
  });

  it("moves again once another row has been entered in between", () => {
    const start = startArrangement([1, 2, 3], 1);
    const down = arrangeOver(start, 3);
    const onItself = arrangeOver(down, 1);
    expect(arrangeOver(onItself, 3).order).toEqual([2, 1, 3]);
  });

  it("keeps the server order it started from", () => {
    const start = startArrangement([1, 2, 3], 1);
    expect(arrangeOver(start, 3).base).toEqual([1, 2, 3]);
  });
});

describe("moveTodoTo", () => {
  it("moves an id down to where the target sits", () => {
    expect(moveTodoTo([1, 2, 3, 4], 1, 3)).toEqual([2, 3, 1, 4]);
  });

  it("moves an id up to where the target sits", () => {
    expect(moveTodoTo([1, 2, 3, 4], 4, 2)).toEqual([1, 4, 2, 3]);
  });

  it("leaves the order alone when the target is the moved id", () => {
    expect(moveTodoTo([1, 2, 3], 2, 2)).toEqual([1, 2, 3]);
  });

  it("leaves the order alone when an id is not in it", () => {
    expect(moveTodoTo([1, 2, 3], 9, 2)).toEqual([1, 2, 3]);
    expect(moveTodoTo([1, 2, 3], 2, 9)).toEqual([1, 2, 3]);
  });

  it("does not mutate the given order", () => {
    const order = [1, 2, 3];
    moveTodoTo(order, 1, 3);
    expect(order).toEqual([1, 2, 3]);
  });
});

describe("sameTodoOrder", () => {
  it("is true for the same sequence", () => {
    expect(sameTodoOrder([1, 2, 3], [1, 2, 3])).toBe(true);
  });

  it("is false for the same ids in another sequence", () => {
    expect(sameTodoOrder([1, 2, 3], [1, 3, 2])).toBe(false);
  });

  it("is false for different lengths", () => {
    expect(sameTodoOrder([1, 2], [1, 2, 3])).toBe(false);
  });
});

describe("sortByTodoOrder", () => {
  it("lays the items out in the given order", () => {
    const items = [{ id: 1 }, { id: 2 }, { id: 3 }];
    expect(sortByTodoOrder(items, [3, 1, 2])).toEqual([
      { id: 3 },
      { id: 1 },
      { id: 2 },
    ]);
  });

  it("drops ids the items no longer carry", () => {
    expect(sortByTodoOrder([{ id: 1 }, { id: 2 }], [2, 9, 1])).toEqual([
      { id: 2 },
      { id: 1 },
    ]);
  });

  it("appends items the order never named", () => {
    expect(sortByTodoOrder([{ id: 1 }, { id: 2 }, { id: 3 }], [3])).toEqual([
      { id: 3 },
      { id: 1 },
      { id: 2 },
    ]);
  });
});
